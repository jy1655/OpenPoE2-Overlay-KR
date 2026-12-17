package overlay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
	"poe2filter/internal/useragent"
)

const catalogBaseURL = "https://www.pathofexile.com/api/trade2/data"

// The endpoint files are fetched again after a day; a refresh asked for by
// hand fetches every file older than a minute.
const (
	catalogMaxAge     = 24 * time.Hour
	catalogRefreshAge = time.Minute
)

// GameBasesGroup is the item group of the bases the trade site's list
// leaves out (withGameBases).
const GameBasesGroup = "game"

type StatEntry struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Type string `json:"type"`
}

type StatGroup struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Entries []StatEntry `json:"entries"`
}

type SelectOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type optionList struct {
	Options []SelectOption `json:"options"`
}

type TradeFilter struct {
	ID     string     `json:"id"`
	Text   string     `json:"text"`
	MinMax bool       `json:"minMax"`
	Option optionList `json:"option"`
	// Input is set for free-text filters (the seller account name).
	Input *FilterInput `json:"input,omitempty"`
}

type FilterInput struct {
	Placeholder string `json:"placeholder"`
}

type FilterGroup struct {
	ID      string        `json:"id"`
	Title   string        `json:"title"`
	Filters []TradeFilter `json:"filters"`
}

type ItemEntry struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Name string `json:"name,omitempty"`
}

type ItemGroup struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Entries []ItemEntry `json:"entries"`
}

// Catalog is the normalized data the two overlay windows consume. The raw
// endpoint responses remain on disk so new GGG fields are not destroyed.
type Catalog struct {
	Stats   []StatGroup   `json:"stats"`
	Items   []ItemGroup   `json:"items"`
	Filters []FilterGroup `json:"filters"`
	// Currencies are the trade site's exchange items by the id listings price
	// in ("divine", "exalted"), with their name and icon.
	Currencies  []CurrencyEntry `json:"currencies"`
	UpdatedAtMs int64           `json:"updatedAtMs"`
}

type CurrencyEntry struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Image string `json:"image"`
	// Group is the exchange section ("Currency", "Ritual", "Waystones"...).
	Group string `json:"group"`
}

type staticGroup struct {
	ID      string `json:"id"`
	Entries []struct {
		ID    string `json:"id"`
		Text  string `json:"text"`
		Image string `json:"image"`
	} `json:"entries"`
}

// iconBase serves the trade site's images (item and currency icons alike).
const iconBase = "https://web.poecdn.com"

func currenciesFrom(groups []staticGroup) []CurrencyEntry {
	out := []CurrencyEntry{}
	seen := map[string]bool{}
	for _, group := range groups {
		for _, e := range group.Entries {
			if e.ID == "" || e.Image == "" || seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			image := e.Image
			if strings.HasPrefix(image, "/") {
				image = iconBase + image
			}
			out = append(out, CurrencyEntry{ID: e.ID, Text: e.Text, Image: image, Group: group.ID})
		}
	}
	return out
}

type response[T any] struct {
	Result []T `json:"result"`
}

type CatalogStore struct {
	dir    string
	client *http.Client
	// base is the data API, suffix marks the cached files of a language
	// edition ("trade_stats.de.json").
	base, suffix string
	// statsOnly loads the modifier catalog alone (a language edition: the
	// item reader needs nothing else from it).
	statsOnly bool

	mu      sync.RWMutex
	value   Catalog
	loaded  bool
	loading chan struct{}
	// force makes the next load fetch the files again though they are not a
	// day old yet (Refresh). forKey is written down once that fetch has
	// brought every list (FetchAgainFor).
	force  bool
	forKey string
	// renewing is set while Renew fetches behind the readers' backs; retryAt
	// holds it off after a fetch that did not bring every list.
	renewing bool
	retryAt  time.Time

	// Rename, when set, gives an item's current name (see currentItems).
	Rename func(string) string
}

func NewCatalogStore(dataDir string) *CatalogStore {
	return &CatalogStore{
		dir:    filepath.Join(dataDir, "data"),
		client: &http.Client{Timeout: 20 * time.Second},
		base:   catalogBaseURL,
	}
}

// NewLocaleCatalogStore is the catalog of a trade site language edition
// (TradeHosts): its stats share the English ids, in that language's words.
func NewLocaleCatalogStore(dataDir, lang string) *CatalogStore {
	s := NewCatalogStore(dataDir)
	s.base = "https://" + TradeHostFor(lang) + "/api/trade2/data"
	s.suffix = "." + lang
	if lang == "ko" {
		s.suffix += ".kakao"
	}
	s.statsOnly = true
	return s
}

// Load returns the in-memory catalog and performs at most one concurrent disk
// or network refresh. Endpoint files are refreshed daily; stale data wins over
// a network failure so an update outage never disables price checking.
func (s *CatalogStore) Load(ctx context.Context) (Catalog, error) {
	s.mu.RLock()
	if s.loaded {
		v := s.value
		s.mu.RUnlock()
		return v, nil
	}
	loading := s.loading
	s.mu.RUnlock()
	if loading != nil {
		select {
		case <-loading:
			s.mu.RLock()
			defer s.mu.RUnlock()
			return s.value, nil
		case <-ctx.Done():
			return Catalog{}, ctx.Err()
		}
	}

	s.mu.Lock()
	if s.loaded {
		v := s.value
		s.mu.Unlock()
		return v, nil
	}
	if s.loading != nil {
		loading = s.loading
		s.mu.Unlock()
		select {
		case <-loading:
			s.mu.RLock()
			defer s.mu.RUnlock()
			return s.value, nil
		case <-ctx.Done():
			return Catalog{}, ctx.Err()
		}
	}
	s.loading = make(chan struct{})
	loading = s.loading
	s.mu.Unlock()

	value, err := s.load(ctx)
	s.mu.Lock()
	if err == nil {
		s.value = value
		s.loaded = true
	}
	close(loading)
	s.loading = nil
	s.mu.Unlock()
	return value, err
}

// CachedCurrencyName formats a live alert without waiting for a catalog download.
func (s *CatalogStore) CachedCurrencyName(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, currency := range s.value.Currencies {
		if currency.ID == id && currency.Text != "" {
			return currency.Text
		}
	}
	return id
}

// FetchAgainFor makes the first load fetch the lists again unless they were
// already fetched for this key, the app's version: a new version of the app
// often follows a new version of the game, whose lists the stored copies of
// the day may not hold yet. A start without the site tries again next time.
func (s *CatalogStore) FetchAgainFor(key string) {
	if key == "" {
		return
	}
	if old, err := os.ReadFile(s.keyPath()); err == nil && string(old) == key {
		return
	}
	s.mu.Lock()
	s.force, s.forKey = true, key
	s.mu.Unlock()
}

// keyPath is the store's own note of the key its lists were fetched for; a
// language edition keeps one beside the English store's.
func (s *CatalogStore) keyPath() string {
	return filepath.Join(s.dir, "trade_catalog"+s.suffix+".for")
}

// Refresh fetches the endpoint files again and returns the new catalog; a
// file that cannot be fetched keeps its stored copy.
func (s *CatalogStore) Refresh(ctx context.Context) (Catalog, error) {
	s.mu.Lock()
	s.loaded = false
	s.force = true
	s.mu.Unlock()
	return s.Load(ctx)
}

// renewRetry is how long Renew waits after a fetch that did not bring every
// list.
const renewRetry = time.Hour

// Renew fetches the lists again when a stored one is older than a day, or
// older than since (the zero time and a time still ahead ask for nothing):
// an app that stays open would otherwise keep the lists it started with.
// The new catalog is put in place once every list is there; until then, and
// while the site cannot be reached, readers keep the one they have and a
// later call tries again. It reports whether a new catalog is in place.
func (s *CatalogStore) Renew(ctx context.Context, since time.Time) bool {
	now := time.Now()
	limit := now.Add(-catalogMaxAge)
	if since.After(limit) && !since.After(now) {
		limit = since
	}
	if at, ok := s.storedAt(); !ok || !at.Before(limit) {
		return false
	}
	s.mu.Lock()
	if !s.loaded {
		// Not read yet: the first load fetches them.
		s.force = true
		s.mu.Unlock()
		return false
	}
	if s.renewing || now.Before(s.retryAt) {
		s.mu.Unlock()
		return false
	}
	s.renewing = true
	s.mu.Unlock()

	value, err := s.read(ctx, catalogRefreshAge, "")

	s.mu.Lock()
	defer s.mu.Unlock()
	s.renewing = false
	if err != nil || time.UnixMilli(value.UpdatedAtMs).Before(limit) {
		s.retryAt = time.Now().Add(renewRetry)
		return false
	}
	s.value = value
	return true
}

// storedAt is when the oldest of the stored lists was fetched; false when
// one is missing (the first load fetches it).
func (s *CatalogStore) storedAt() (time.Time, bool) {
	names := []string{"trade_stats.json"}
	if !s.statsOnly {
		names = append(names, "trade_items.json", "trade_filters.json")
	}
	var oldest time.Time
	for _, name := range names {
		fi, err := os.Stat(s.path(name))
		if err != nil {
			return time.Time{}, false
		}
		if oldest.IsZero() || fi.ModTime().Before(oldest) {
			oldest = fi.ModTime()
		}
	}
	return oldest, true
}

// path is where a list is stored; a language edition's carry its name
// ("trade_stats.de.json").
func (s *CatalogStore) path(filename string) string {
	if s.suffix != "" {
		filename = strings.TrimSuffix(filename, ".json") + s.suffix + ".json"
	}
	return filepath.Join(s.dir, filename)
}

func (s *CatalogStore) load(ctx context.Context) (Catalog, error) {
	s.mu.Lock()
	maxAge, key := catalogMaxAge, ""
	if s.force {
		maxAge, key, s.force = catalogRefreshAge, s.forKey, false
	}
	s.mu.Unlock()
	return s.read(ctx, maxAge, key)
}

// read builds the catalog from the stored lists, fetching those older than
// maxAge; key is written down once every list is a fetched one.
func (s *CatalogStore) read(ctx context.Context, maxAge time.Duration, key string) (Catalog, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return Catalog{}, err
	}
	statsRaw, statsAt, err := s.readOrFetch(ctx, "stats", "trade_stats.json", maxAge)
	if err != nil {
		return Catalog{}, err
	}
	if s.statsOnly {
		var stats response[StatGroup]
		if err := json.Unmarshal(statsRaw, &stats); err != nil {
			return Catalog{}, fmt.Errorf("decode trade stats: %w", err)
		}
		s.settleKey(key, statsAt)
		return Catalog{Stats: stats.Result, UpdatedAtMs: statsAt.UnixMilli()}, nil
	}
	itemsRaw, itemsAt, err := s.readOrFetch(ctx, "items", "trade_items.json", maxAge)
	if err != nil {
		return Catalog{}, err
	}
	filtersRaw, filtersAt, err := s.readOrFetch(ctx, "filters", "trade_filters.json", maxAge)
	if err != nil {
		return Catalog{}, err
	}

	var stats response[StatGroup]
	var items response[ItemGroup]
	var filters response[FilterGroup]
	if err := json.Unmarshal(statsRaw, &stats); err != nil {
		return Catalog{}, fmt.Errorf("decode trade stats: %w", err)
	}
	if err := json.Unmarshal(itemsRaw, &items); err != nil {
		return Catalog{}, fmt.Errorf("decode trade items: %w", err)
	}
	if err := json.Unmarshal(filtersRaw, &filters); err != nil {
		return Catalog{}, fmt.Errorf("decode trade filters: %w", err)
	}
	updated := statsAt
	if itemsAt.Before(updated) {
		updated = itemsAt
	}
	if filtersAt.Before(updated) {
		updated = filtersAt
	}
	// Currency icons are a nicety: without them prices fall back to names.
	currencies := []CurrencyEntry{}
	oldest := updated
	if staticRaw, staticAt, err := s.readOrFetch(ctx, "static", "trade_static.json", maxAge); err == nil {
		var static response[staticGroup]
		if json.Unmarshal(staticRaw, &static) == nil {
			currencies = currentCurrencies(currenciesFrom(static.Result), s.Rename)
		} else {
			staticAt = time.Time{} // not a list: nothing to settle a key on
		}
		if staticAt.Before(oldest) {
			oldest = staticAt
		}
	}
	s.settleKey(key, oldest)
	return Catalog{Stats: stats.Result, Items: withGameBases(currentItems(items.Result, s.Rename)), Filters: filters.Result, Currencies: currencies, UpdatedAtMs: updated.UnixMilli()}, nil
}

// settleKey writes the key down once every list of the load is a fetched one,
// so the next start does not fetch again. A list older than the age a forced
// load accepts was a stored copy standing in for a failed fetch: the key
// stays open and the next start tries again.
func (s *CatalogStore) settleKey(key string, oldest time.Time) {
	if key == "" || time.Since(oldest) >= catalogRefreshAge {
		return
	}
	if os.WriteFile(s.keyPath(), []byte(key), 0o644) == nil {
		s.mu.Lock()
		s.forKey = ""
		s.mu.Unlock()
	}
}

// A stored list stands in when a fetch fails, and one from before a patch
// still names the currencies the patch renamed: they take the game's current
// names (the ids stay), an entry already under the new name staying instead.
// Equipment bases keep the trade site's spelling, which its search knows.
func currentItems(groups []ItemGroup, rename func(string) string) []ItemGroup {
	for i, g := range groups {
		if g.ID != "currency" || rename == nil {
			continue
		}
		have := map[string]bool{}
		for _, e := range g.Entries {
			have[strings.ToLower(e.Type)] = true
		}
		kept := g.Entries[:0:0]
		for _, e := range g.Entries {
			if to := rename(e.Type); to != e.Type {
				if have[strings.ToLower(to)] {
					continue
				}
				have[strings.ToLower(to)] = true
				if e.Text == e.Type {
					e.Text = to
				}
				e.Type = to
			}
			kept = append(kept, e)
		}
		groups[i].Entries = kept
	}
	return groups
}

// currentCurrencies is currentItems for the exchange's items.
func currentCurrencies(list []CurrencyEntry, rename func(string) string) []CurrencyEntry {
	if rename == nil {
		return list
	}
	have := map[string]bool{}
	for _, e := range list {
		have[strings.ToLower(e.Text)] = true
	}
	out := list[:0:0]
	for _, e := range list {
		if to := rename(e.Text); to != e.Text {
			if have[strings.ToLower(to)] {
				continue
			}
			have[strings.ToLower(to)] = true
			e.Text = to
		}
		out = append(out, e)
	}
	return out
}

// withGameBases adds, as a group of their own, the bases of the game's base
// table that the trade site's item list leaves out. The site's search knows
// them all the same, so they can be picked and searched like the listed
// ones; a base the site lists later is no longer added.
func withGameBases(groups []ItemGroup) []ItemGroup {
	listed := map[string]bool{}
	for _, group := range groups {
		for _, e := range group.Entries {
			if e.Name == "" {
				listed[strings.ToLower(e.Type)] = true
			}
		}
	}
	var missing []ItemEntry
	for _, base := range trade.BaseNames() {
		if !listed[strings.ToLower(base)] {
			missing = append(missing, ItemEntry{Type: base, Text: base})
		}
	}
	if len(missing) == 0 {
		return groups
	}
	return append(groups[:len(groups):len(groups)], ItemGroup{ID: GameBasesGroup, Label: "Bases", Entries: missing})
}

func (s *CatalogStore) readOrFetch(ctx context.Context, endpoint, filename string, maxAge time.Duration) ([]byte, time.Time, error) {
	path := s.path(filename)
	var cached []byte
	var cachedAt time.Time
	if fi, err := os.Stat(path); err == nil {
		cachedAt = fi.ModTime()
		cached, _ = os.ReadFile(path)
		if len(cached) > 0 && time.Since(cachedAt) < maxAge {
			return cached, cachedAt, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/"+endpoint, nil)
	if err == nil {
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", useragent.Value())
		if resp, getErr := s.client.Do(req); getErr == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
				if readErr == nil && json.Valid(raw) {
					if writeErr := prices.WriteFileAtomic(path, raw); writeErr == nil {
						return raw, time.Now(), nil
					}
					// Used for this run, but not stored: old enough that a
					// version key waiting on it stays open (settleKey).
					return raw, time.Now().Add(-catalogRefreshAge), nil
				}
			}
		}
	}
	if len(cached) > 0 {
		return cached, cachedAt, nil
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	return nil, time.Time{}, fmt.Errorf("trade catalog %s is unavailable", endpoint)
}
