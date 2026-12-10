package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"poe2filter/internal/collector"
	"poe2filter/internal/prices"
)

// economyPause spaces poe2scout requests made inside one refresh. Call it
// only while holding economyMu (from a cachedEconomy fetch).
func (s *AppService) economyPause() {
	if delay := time.Until(s.economyNext); delay > 0 {
		time.Sleep(delay)
	}
	s.economyNext = time.Now().Add(1200 * time.Millisecond)
}

func (s *AppService) economyMarket(league, category string) (EconomyResult[collector.MarketSnapshot], error) {
	return cachedEconomy(s, league, "market-"+category, func(time.Time) (collector.MarketSnapshot, error) {
		snap, err := collector.FetchMarket(context.Background(), collector.NewHTTPClient(), league, category, s.economyPause)
		if err != nil {
			return snap, err
		}
		names := make([]string, len(snap.Items))
		for i, it := range snap.Items {
			names[i] = it.Name
		}
		local := koreanNames(names)
		for i := range snap.Items {
			snap.Items[i].Korean = local[snap.Items[i].Name]
		}
		return snap, nil
	})
}

// EconomyMarket returns a category's last eight days on the Currency
// Exchange with the map, rows and relative strength for the queried day.
func (s *AppService) EconomyMarket(league, category string, q collector.MarketQuery) (EconomyResult[collector.MarketView], error) {
	if !slices.Contains(collector.MarketCategories, category) {
		return EconomyResult[collector.MarketView]{}, errors.New("unknown economy category")
	}
	snap, err := s.economyMarket(league, category)
	if err != nil {
		return EconomyResult[collector.MarketView]{Updated: snap.Updated, Attempt: snap.Attempt}, err
	}
	if category != "currency" {
		// The Divine Orb's price comes from the currency category.
		if cur, err := s.economyMarket(league, "currency"); err == nil {
			snap.Data.SetDivine(cur.Data)
		}
	}
	return EconomyResult[collector.MarketView]{Data: collector.ViewMarket(snap.Data, q), Updated: snap.Updated, Attempt: snap.Attempt}, nil
}

// EconomyTimelineView is the league timeline and the replay map for the
// queried day. The replay's snapshot fields are left empty: they are the
// timeline's Market.
type EconomyTimelineView struct {
	collector.Timeline
	Replay collector.MarketView `json:"replay"`
	// Missing lists the keys whose daily record could not be read.
	Missing []string `json:"missing,omitempty"`
}

// EconomyTimeline returns the key currencies since the league start. The
// first call of an hour makes about a dozen requests (more for the hourly
// exchange totals of a long league), spaced for poe2scout's rate limit.
func (s *AppService) EconomyTimeline(league string, q collector.MarketQuery) (EconomyResult[EconomyTimelineView], error) {
	cur, err := s.economyMarket(league, "currency")
	if err != nil {
		return EconomyResult[EconomyTimelineView]{Updated: cur.Updated, Attempt: cur.Attempt}, err
	}
	updated, attempt := cur.Updated, cur.Attempt
	merge := func(u, a time.Time) {
		if u.Before(updated) {
			updated = u
		}
		if a.After(attempt) {
			attempt = a
		}
	}
	var items []collector.MarketItem
	for _, key := range collector.TimelineKeys {
		for _, it := range cur.Data.Items {
			if it.Key == key {
				items = append(items, it)
			}
		}
	}
	var view EconomyTimelineView
	stats := make([]collector.DailyStats, len(items))
	start := time.Time{}
	for i, it := range items {
		r, err := cachedEconomy(s, league, fmt.Sprintf("daily-%d", it.ID), func(time.Time) (collector.DailyStats, error) {
			return collector.FetchDailyStats(context.Background(), collector.NewHTTPClient(), league, it.ID)
		})
		if err != nil {
			view.Missing = append(view.Missing, it.Key)
			continue
		}
		merge(r.Updated, r.Attempt)
		stats[i] = r.Data
		if it.Key == "divine" {
			start = collector.LeagueStart(r.Data.Stats)
		}
	}
	path := economyPath(s, league, "hours")
	prev, _ := storedEconomy[collector.MarketHours](path)
	hours, err := cachedEconomy(s, league, "hours", func(time.Time) (collector.MarketHours, error) {
		return collector.FetchMarketHours(context.Background(), collector.NewHTTPClient(), league, prev.Data, start.Unix(), s.economyPause)
	})
	if err == nil {
		merge(hours.Updated, hours.Attempt)
	}
	view.Timeline = collector.BuildTimeline(items, stats, hours.Data)
	if len(view.Market.Days) == 0 {
		return EconomyResult[EconomyTimelineView]{Updated: updated, Attempt: attempt}, errors.New("no league record")
	}
	view.Replay = collector.ViewMarket(view.Market, q)
	view.Replay.MarketSnapshot = collector.MarketSnapshot{}
	return EconomyResult[EconomyTimelineView]{Data: view, Updated: updated, Attempt: attempt}, nil
}

// EconomyPreset is a saved set of market filters.
type EconomyPreset struct {
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	MinTraded float64 `json:"minTraded"`
	Sort      string  `json:"sort"`
	Base      string  `json:"base"`
	Window    int     `json:"window"`
	Metric    string  `json:"metric"`
}

// EconomyPresetLimit is how many presets can be saved, as on POE2WAY.
const EconomyPresetLimit = 20

const economyPresetNameLimit = 40

var economyPresetMu sync.Mutex

type economyPresetFile struct {
	Version int             `json:"version"`
	Presets []EconomyPreset `json:"presets"`
}

func economyPresetPath(s *AppService) string {
	return filepath.Join(s.meta.DataDir, "economy_presets.json")
}

// EconomyPresets returns the saved presets; a missing or unreadable file
// reads as none.
func (s *AppService) EconomyPresets() []EconomyPreset {
	economyPresetMu.Lock()
	defer economyPresetMu.Unlock()
	var f economyPresetFile
	b, err := os.ReadFile(economyPresetPath(s))
	if err != nil || json.Unmarshal(b, &f) != nil {
		return []EconomyPreset{}
	}
	list, err := normalizePresets(f.Presets)
	if err != nil {
		return []EconomyPreset{}
	}
	return list
}

// SaveEconomyPresets replaces the saved presets and returns them as stored.
func (s *AppService) SaveEconomyPresets(list []EconomyPreset) ([]EconomyPreset, error) {
	list, err := normalizePresets(list)
	if err != nil {
		return nil, err
	}
	economyPresetMu.Lock()
	defer economyPresetMu.Unlock()
	b, err := json.MarshalIndent(economyPresetFile{Version: 1, Presets: list}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := prices.WriteFileAtomic(economyPresetPath(s), b); err != nil {
		return nil, err
	}
	return list, nil
}

// normalizePresets trims names, replaces unknown values with defaults and
// keeps one preset per name (the later one, in the earlier one's place).
func normalizePresets(in []EconomyPreset) ([]EconomyPreset, error) {
	out := []EconomyPreset{}
	at := map[string]int{}
	for _, p := range in {
		p.Name = strings.Join(strings.Fields(p.Name), " ")
		if p.Name == "" {
			return nil, errors.New("a preset needs a name")
		}
		if utf8.RuneCountInString(p.Name) > economyPresetNameLimit {
			p.Name = string([]rune(p.Name)[:economyPresetNameLimit])
		}
		if !slices.Contains(collector.MarketCategories, p.Category) {
			p.Category = "currency"
		}
		if math.IsNaN(p.MinTraded) || math.IsInf(p.MinTraded, 0) || p.MinTraded < 0 {
			p.MinTraded = 0
		}
		if !slices.Contains([]string{"value", "strength", "change", "price", "name", "day", "three"}, p.Sort) {
			p.Sort = "value"
		}
		if !slices.Contains([]string{"divine", "exalted", "median"}, p.Base) {
			p.Base = "divine"
		}
		if p.Window != 3 {
			p.Window = 1
		}
		if p.Metric != "quantity" {
			p.Metric = "value"
		}
		if i, ok := at[p.Name]; ok {
			out[i] = p
			continue
		}
		at[p.Name] = len(out)
		out = append(out, p)
	}
	if len(out) > EconomyPresetLimit {
		return nil, fmt.Errorf("at most %d presets", EconomyPresetLimit)
	}
	return out, nil
}
