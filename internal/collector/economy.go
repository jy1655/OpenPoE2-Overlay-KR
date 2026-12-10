package collector

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type EconomyItem struct {
	ID       int     `json:"id"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
	Korean   string  `json:"korean,omitempty"`
	Category string  `json:"category"`
	Price    float64 `json:"price"` // league base currency
}

func EconomyItems(ctx context.Context, c *http.Client, league string) ([]EconomyItem, error) {
	items, err := fetchScoutItems(ctx, c, league)
	if err != nil {
		return nil, err
	}
	var out []EconomyItem
	for _, i := range items {
		switch i.CategoryApiId {
		case "currency", "essences", "fragments", "runes":
		case "ritual":
			if !strings.HasPrefix(i.Text, "Omen of ") {
				continue
			}
		default:
			continue
		}
		if i.ItemID > 0 && i.ApiId != "" && i.ApiId != "sep" {
			out = append(out, EconomyItem{ID: i.ItemID, Key: i.ApiId, Name: i.Text, Category: i.CategoryApiId, Price: i.CurrentPrice})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no economy items for %q", league)
	}
	return out, nil
}

type economyHistory struct {
	PriceHistory []struct {
		Price    float64
		Time     time.Time
		Quantity int
	}
}

// Daily contains the hourly quote at each of eight daily checkpoints, oldest first.
// A zero represents a missing observation, never a zero-valued currency.
type EconomySeries struct {
	Daily [8]float64 `json:"daily"`
	Day   *float64   `json:"day"`
	Week  *float64   `json:"week"`
	Trend *float64   `json:"trend"`
	Span  int        `json:"span"`
}

func EconomyHistory(ctx context.Context, c *http.Client, league string, id int, unit string, now time.Time) (EconomySeries, error) {
	end := now.UTC().Truncate(time.Hour)
	path := fmt.Sprintf(scoutAPIURL, url.PathEscape(LeagueSlug(league)))
	query := url.Values{"logCount": {"176"}, "endTime": {end.Format(time.RFC3339)}, "referenceCurrency": {unit}}
	var history economyHistory
	err := getJSON(ctx, c, fmt.Sprintf("%s/%d/History?%s", path, id, query.Encode()), &history)
	if err != nil {
		return EconomySeries{}, err
	}
	if history.PriceHistory == nil {
		return EconomySeries{}, fmt.Errorf("missing PriceHistory")
	}
	// The endpoint excludes endTime and labels each bin by its start.
	return history.series(end.Add(-time.Hour)), nil
}

func (h economyHistory) series(latest time.Time) EconomySeries {
	var s EconomySeries
	for i := range s.Daily {
		target := latest.Add(time.Duration(i-7) * 24 * time.Hour)
		var best time.Time
		for _, p := range h.PriceHistory {
			if p.Quantity > 0 && p.Price > 0 && !p.Time.After(target) && target.Sub(p.Time) <= 2*time.Hour && p.Time.After(best) {
				s.Daily[i] = p.Price
				best = p.Time
			}
		}
	}
	s.Day = percentChange(s.Daily[6], s.Daily[7])
	s.Week = percentChange(s.Daily[0], s.Daily[7])
	s.Trend, s.Span = trend(s.Daily)
	return s
}

func percentChange(before, after float64) *float64 {
	if before <= 0 || after <= 0 {
		return nil
	}
	p := (after/before - 1) * 100
	return &p
}

// Regress log(price) on elapsed days. Require four observations spanning at
// least three days, including today's quote, before converting to % per day.
func trend(daily [8]float64) (*float64, int) {
	if daily[7] <= 0 {
		return nil, 0
	}
	var n, x, y, xx, xy float64
	first := 7
	for day, price := range daily {
		if price <= 0 {
			continue
		}
		first = min(first, day)
		d, l := float64(day), math.Log(price)
		n++
		x += d
		y += l
		xx += d * d
		xy += d * l
	}
	if n < 4 {
		return nil, 0
	}
	slope := (n*xy - x*y) / (n*xx - x*x)
	p := 100 * math.Expm1(slope)
	if math.Abs(p) < 1e-9 {
		p = 0
	}
	return &p, 7 - first
}
