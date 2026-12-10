package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

type stashScope struct {
	Host, League, Account, Currency string
	Amount                          int
	Tabs                            []string
}

func scopeFor(c *trade.Client, settings overlay.Settings) stashScope {
	var tabs []string
	for _, tab := range strings.Split(settings.StashTabs, "\n") {
		if tab = strings.TrimSpace(tab); tab != "" {
			tabs = append(tabs, tab)
		}
	}
	slices.Sort(tabs)
	scope := stashScope{Host: c.Host(), League: c.League(), Account: settings.StashAccount, Tabs: slices.Compact(tabs)}
	if settings.StashPriceFallback {
		scope.Currency, scope.Amount = settings.StashCurrency, settings.StashAmount
	}
	return scope
}
func (s stashScope) file(dir string) string {
	raw, _ := json.Marshal(s)
	return filepath.Join(dir, "stash", fmt.Sprintf("%x.json", sha256.Sum256(raw)))
}

type PublicStashItem struct {
	Name, Tab         string
	X, Y, W, H, Count int
	ValueEx           float64
	Source            string
	Samples           int
}
type TabWorth struct {
	Name    string
	Ex      float64
	Unknown int
	Delta   *float64
}
type StashSummary struct {
	At      int64
	Ex      float64
	Tabs    []TabWorth
	Unknown int
	Delta   *float64
}
type stashDetail struct {
	Items             []PublicStashItem
	DivineEx, ChaosEx float64
}

type stashBook struct {
	Prior             map[int64]stashDetail
	DetailsMissing    bool
	FoundTabs         []string
	History           []StashSummary
	Items             []PublicStashItem
	DivineEx, ChaosEx float64
}
type StashReport struct {
	Scope          string
	DetailsMissing bool
	FoundTabs      []string
	Busy           bool
	Phase, Error   string
	Done, Total    int
	History        []StashSummary
	Items          []PublicStashItem
}
type publicStashState struct {
	mu            sync.Mutex
	cancel        context.CancelFunc
	runPath       string
	discoveryPath string
	foundTabs     []string
	phase, err    string
	done, total   int
	path          string
	book          stashBook
	next          time.Time
	schedule      string
	pending       string
	bindings      map[stashKey]string
}

// All readers take immutable snapshots. A new scope loads its own file;
// corrupt history stays on disk and prevents a replacement write.
func (st *publicStashState) load(path string) error {
	if path == st.path {
		return nil
	}
	var book stashBook
	raw, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(raw, &book); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	st.path, st.book, st.pending, st.bindings = path, book, "", nil
	return nil
}

type StashCurrencyOption struct{ ID, Name string }

// Keep the protocol token in the note while showing the game's currency name.
func (s *AppService) GetStashCurrencies() ([]StashCurrencyOption, error) {
	currencies, err := s.TradeCurrencies()
	if err != nil {
		return nil, err
	}
	lang := s.gameLanguage()
	if s.overlayClient.Host() == trade.KakaoHost {
		lang = "ko"
	}
	loc := overlay.LocaleByLang(lang)
	var options []StashCurrencyOption
	for _, e := range currencies {
		name := e.Text
		if loc != nil {
			if names := loc.NamesFor([]string{name}); len(names) > 0 {
				slices.Sort(names)
				name = names[0]
			}
		}
		options = append(options, StashCurrencyOption{e.ID, name})
	}
	return options, nil
}

func (s *AppService) GetStashReport() (StashReport, error) {
	cfg := s.GetOverlaySettings()
	scope := scopeFor(s.overlayClient, cfg)
	path := scope.file(s.meta.DataDir)
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := st.load(path); err != nil {
		return StashReport{}, err
	}
	r := StashReport{Scope: filepath.Base(path), DetailsMissing: st.book.DetailsMissing, Busy: st.cancel != nil, History: st.book.History, Items: st.book.Items}
	r.FoundTabs = st.book.FoundTabs
	scope.Tabs = nil
	key := scope.file(s.meta.DataDir)
	if st.discoveryPath == key {
		r.FoundTabs = st.foundTabs
	} else if len(r.FoundTabs) > 0 {
		st.discoveryPath, st.foundTabs = key, r.FoundTabs
	}
	if path == st.runPath {
		r.Phase, r.Error, r.Done, r.Total = st.phase, st.err, st.done, st.total
	}
	return r, nil
}
func (s *AppService) DeleteLatestStash(scope string, at int64) error {
	path := scopeFor(s.overlayClient, s.GetOverlaySettings()).file(s.meta.DataDir)
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cancel != nil || filepath.Base(path) != scope {
		return errors.New("stash changed")
	}
	if err := st.load(path); err != nil {
		return err
	}
	return st.deleteLatest(at)
}

func (st *publicStashState) deleteLatest(at int64) error {
	b := st.book
	n := len(b.History)
	if n == 0 || b.History[n-1].At != at {
		return errors.New("stash history changed")
	}
	b.History = b.History[:n-1]
	var detail stashDetail
	b.DetailsMissing = false
	if n > 1 {
		key := b.History[n-2].At
		var ok bool
		detail, ok = b.Prior[key]
		b.DetailsMissing = !ok
		b.Prior = maps.Clone(b.Prior)
		delete(b.Prior, key)
	}
	b.Items, b.DivineEx, b.ChaosEx = detail.Items, detail.DivineEx, detail.ChaosEx
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if err = prices.WriteFileAtomic(st.path, raw); err != nil {
		return err
	}
	st.book, st.pending, st.bindings = b, "", nil
	st.phase, st.err = "", ""
	return nil
}

func (s *AppService) CancelStashRecord() {
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cancel != nil {
		st.cancel()
	}
}
func (s *AppService) RecordStash() error       { return s.startStash(false) }
func (s *AppService) DiscoverStashTabs() error { return s.startStash(true) }
func (s *AppService) startStash(discoverOnly bool) error {
	cfg := s.GetOverlaySettings()
	c := s.overlayClient.PublicReader()
	scope := scopeFor(c, cfg)
	if scope.Account == "" {
		return fmt.Errorf("account name required")
	}
	if cfg.StashPriceFallback && (len(strings.Fields(scope.Currency)) != 1 || strings.TrimSpace(scope.Currency) != scope.Currency) {
		return fmt.Errorf("enter one trade currency ID")
	}
	path := scope.file(s.meta.DataDir)
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cancel != nil {
		return fmt.Errorf("collection already running")
	}
	if err := st.load(path); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel, st.runPath, st.phase, st.err, st.done, st.total = cancel, path, "search", "", 0, 0
	prev := st.book
	progress := func(phase string, n, total int) {
		st.mu.Lock()
		st.phase, st.done, st.total = phase, n, total
		st.mu.Unlock()
	}
	go func() {
		defer cancel()
		book, err := s.collectPublic(ctx, c, scope, prev, discoverOnly, progress)
		st.mu.Lock()
		defer st.mu.Unlock()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil && !discoverOnly {
			var raw []byte
			raw, err = json.Marshal(book)
			if err == nil {
				err = prices.WriteFileAtomic(path, raw)
			}
			if err == nil && st.path == path {
				st.book = book
			}
		}
		st.cancel = nil
		if err != nil {
			st.phase = "failed"
			st.err = err.Error()
			if errors.Is(err, context.Canceled) {
				st.phase = "cancelled"
				st.err = ""
			}
		} else {
			scope.Tabs = nil
			st.discoveryPath, st.foundTabs = scope.file(s.meta.DataDir), book.FoundTabs
			if discoverOnly {
				st.phase = "found"
			} else {
				st.phase = "saved"
			}
		}
	}()
	return nil
}

func (s *AppService) stashSchedule(now time.Time) {
	cfg := s.GetOverlaySettings()
	st := &s.publicStash
	key := fmt.Sprintf("%s/%d", scopeFor(s.overlayClient, cfg).file(s.meta.DataDir), cfg.StashMinutes)
	st.mu.Lock()
	interval := time.Duration(cfg.StashMinutes) * time.Minute
	if key != st.schedule {
		st.schedule = key
		st.next = now.Add(interval)
	}
	due := cfg.StashAccount != "" && interval > 0 && st.cancel == nil && !now.Before(st.next)
	if due {
		st.next = now.Add(interval)
	}
	st.mu.Unlock()
	if due {
		_ = s.RecordStash()
	}
}

func (s *AppService) collectPublic(ctx context.Context, c *trade.Client, scope stashScope, prev stashBook, discoverOnly bool, progress func(string, int, int)) (stashBook, error) {
	catalog := func() (trade.StashPartitions, error) {
		cat, err := s.overlayCatalog.Load(ctx)
		if err != nil {
			return trade.StashPartitions{}, err
		}
		var p trade.StashPartitions
		for _, g := range cat.Filters {
			for _, f := range g.Filters {
				if f.ID == "category" {
					for _, opt := range f.Option.Options {
						if opt.ID != "" && opt.ID != "any" {
							p.Categories = append(p.Categories, opt.ID)
						}
					}
				}
			}
		}
		// Prefer broad categories. They cover their subcategories on the site.
		sort.SliceStable(p.Categories, func(i, j int) bool { return strings.Count(p.Categories[i], ".") < strings.Count(p.Categories[j], ".") })
		for _, group := range cat.Items {
			for _, e := range group.Entries {
				p.Types = append(p.Types, e.Type)
			}
		}
		return p, nil
	}
	listings, err := c.CollectStash(ctx, scope.Account, scope.Currency, float64(scope.Amount), catalog, func(n, total int) { progress("search", n, total) })
	if err != nil {
		return stashBook{}, err
	}
	var names []string
	for _, row := range listings {
		names = append(names, row.Stash.Name)
	}
	slices.Sort(names)
	names = slices.Compact(names)
	if discoverOnly {
		return stashBook{FoundTabs: names}, nil
	}
	snap := s.eng.Prices()
	if snap != nil && snap.League != "" && !strings.EqualFold(snap.League, scope.League) {
		snap = nil
	}
	var loc *overlay.Locale
	if scope.Host == trade.KakaoHost {
		loc = overlay.LocaleByLang("ko")
	}
	display := overlay.LocaleByLang(s.gameLanguage())
	var items []PublicStashItem
	for i, row := range listings {
		if err := ctx.Err(); err != nil {
			return stashBook{}, err
		}
		if len(scope.Tabs) > 0 && !slices.Contains(scope.Tabs, row.Stash.Name) {
			continue
		}
		progress("value", i+1, len(listings))
		item := valueListed(row, snap, loc)
		if item.Source == "unknown" && !row.Item.Unidentified && (strings.EqualFold(row.Item.Rarity, "rare") || strings.EqualFold(row.Item.Rarity, "magic")) {
			if len(row.Item.ExplicitStats) == 0 && len(row.Item.Mods) > 0 {
				cat, err := s.overlayCatalog.Load(ctx)
				if err != nil {
					return stashBook{}, err
				}
				tagListingStats(listings[i:i+1], cat)
				row = listings[i]
			}
			if err := priceEquipment(ctx, c.Evaluate, row, snap, &item); err != nil {
				return stashBook{}, err
			}
		}
		if display != nil {
			if names := display.NamesFor([]string{item.Name}); len(names) > 0 {
				slices.Sort(names)
				item.Name = names[0]
			}
		}
		items = append(items, item)
	}
	book := summarizeStash(prev, items, scope.Tabs, snap, time.Now())
	book.FoundTabs = names
	return book, nil
}

func valueListed(r trade.EvaluatedListing, snap *prices.Snapshot, loc *overlay.Locale) PublicStashItem {
	name, base := r.Item.Name, r.Item.BaseType
	if name == "" {
		name = base
	}
	p := PublicStashItem{Name: name, Tab: r.Stash.Name, X: -1, Y: -1, W: r.W, H: r.H, Count: max(1, r.Stack), Source: "unknown"}
	if r.Stash.X != nil && r.Stash.Y != nil {
		p.X, p.Y = *r.Stash.X, *r.Stash.Y
	}
	if loc != nil {
		if en, ok := loc.EnglishName(name); ok {
			name = en
		}
		if en, ok := loc.EnglishName(base); ok {
			base = en
		}
	}
	p.Name = name
	if snap == nil {
		return p
	}
	if strings.HasPrefix(strings.ToLower(r.Item.Rarity), "unique") {
		if r.Item.Unidentified {
			return p
		}
		for _, u := range snap.UniqueBases[base].Uniques {
			if strings.EqualFold(u.Name, name) && u.ValueEx > 0 {
				p.ValueEx = u.ValueEx * float64(p.Count)
				p.Source = "unique"
				p.Samples = u.Listings
				break
			}
		}
	} else if q := overlay.QuoteCurrency(snap, base); q.Found {
		p.ValueEx = q.ValueEx * float64(p.Count)
		p.Source = "exchange"
	}
	return p
}

func priceEquipment(ctx context.Context, evaluate func(context.Context, trade.EvaluateRequest) (trade.Evaluation, error), r trade.EvaluatedListing, snap *prices.Snapshot, p *PublicStashItem) error {
	if snap == nil {
		return nil
	}
	q := trade.EvaluateRequest{BaseType: r.Item.BaseType, Rarity: strings.ToLower(r.Item.Rarity)}
	stats := slices.Clone(r.Item.ExplicitStats)
	for _, mod := range r.Item.Mods {
		if strings.HasPrefix(mod.StatID, "explicit.stat_") {
			stats = append(stats, mod.StatID)
		}
	}
	slices.Sort(stats)
	for _, id := range slices.Compact(stats) {
		q.Stats = append(q.Stats, trade.SelectedStat{ID: id})
	}
	if len(q.Stats) == 0 || q.BaseType == "" {
		return nil
	}
	result, err := evaluate(ctx, q)
	if err != nil {
		var api *trade.APIError
		if errors.As(err, &api) && api.Status == 400 {
			return nil
		}
		return err
	}
	var values []float64
	for _, comp := range result.Listings {
		if comp.Account == "" || strings.EqualFold(comp.Account, r.Account) || comp.Item.Unidentified || comp.Item.Corrupted != r.Item.Corrupted {
			continue
		}
		if ex, ok := snap.ToEx(comp.Amount, comp.Currency); ok && ex > 0 {
			values = append(values, ex)
		}
	}
	if len(values) > 0 {
		slices.Sort(values)
		n := len(values)
		p.Source = "comparable"
		p.Samples = n
		p.ValueEx = (values[(n-1)/2] + values[n/2]) / 2
	}
	return nil
}

func summarizeStash(prev stashBook, items []PublicStashItem, names []string, snap *prices.Snapshot, now time.Time) stashBook {
	summary := StashSummary{At: now.UnixMilli()}
	if n := len(prev.History); n > 0 && summary.At <= prev.History[n-1].At {
		summary.At = prev.History[n-1].At + 1
	}
	tabs := map[string]TabWorth{}
	for _, name := range names {
		tabs[name] = TabWorth{Name: name}
	}
	for _, p := range items {
		tab := tabs[p.Tab]
		tab.Name = p.Tab
		if p.Source == "unknown" {
			tab.Unknown++
			summary.Unknown++
		}
		tab.Ex += p.ValueEx
		summary.Ex += p.ValueEx
		tabs[p.Tab] = tab
	}
	if n := len(prev.History); n > 0 {
		for _, old := range prev.History[n-1].Tabs {
			tab, ok := tabs[old.Name]
			if !ok {
				tab.Name = old.Name
			}
			d := tab.Ex - old.Ex
			tab.Delta = &d
			if ok || old.Ex != 0 {
				tabs[old.Name] = tab
			}
		}
	}
	for _, tab := range tabs {
		summary.Tabs = append(summary.Tabs, tab)
	}
	slices.SortFunc(summary.Tabs, func(a, b TabWorth) int { return strings.Compare(a.Name, b.Name) })
	if n := len(prev.History); n > 0 {
		d := summary.Ex - prev.History[n-1].Ex
		summary.Delta = &d
	}
	slices.SortStableFunc(items, func(a, b PublicStashItem) int {
		if a.ValueEx > b.ValueEx {
			return -1
		}
		if a.ValueEx < b.ValueEx {
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	q := overlay.QuoteCurrency(snap, "Exalted Orb")
	prior := maps.Clone(prev.Prior)
	if n := len(prev.History); n > 0 && !prev.DetailsMissing {
		if prior == nil {
			prior = make(map[int64]stashDetail)
		}
		prior[prev.History[n-1].At] = stashDetail{prev.Items, prev.DivineEx, prev.ChaosEx}
	}
	return stashBook{Prior: prior, History: append(slices.Clone(prev.History), summary), Items: items, DivineEx: q.DivineEx, ChaosEx: q.ChaosEx}
}

func (s *AppService) BindStashTab(name string) error {
	path := scopeFor(s.overlayClient, s.GetOverlaySettings()).file(s.meta.DataDir)
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := st.load(path); err != nil {
		return err
	}
	history := st.book.History
	if len(history) == 0 {
		return fmt.Errorf("record a snapshot first")
	}
	for _, t := range history[len(history)-1].Tabs {
		if t.Name == name {
			st.pending = name
			return nil
		}
	}
	return fmt.Errorf("unknown tab")
}

func (s *AppService) publicStashView(cfg overlay.Settings, g invscan.Grid, hash uint64, manual bool) (StashView, bool) {
	if cfg.StashAccount == "" || cfg.StashScreenOnly {
		return StashView{}, false
	}
	scope := scopeFor(s.overlayClient, cfg)
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := st.load(scope.file(s.meta.DataDir)); err != nil || len(st.book.History) == 0 {
		return StashView{}, false
	}
	key := stashKey{scope.League, g.Cols, hash}
	if manual && st.pending != "" {
		if st.bindings == nil {
			st.bindings = map[stashKey]string{}
		}
		st.bindings[key] = st.pending
		st.pending = ""
	}
	return tradeStashView(st.book, s.eng.Config().MinValueUnit, st.bindings[key], g, cfg.StashThreshold), true
}

func (s *AppService) matchesBoundTab(cfg overlay.Settings, g invscan.Grid, hash uint64, name string) bool {
	if cfg.StashAccount == "" || cfg.StashScreenOnly {
		return true
	}
	scope := scopeFor(s.overlayClient, cfg)
	st := &s.publicStash
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.path != scope.file(s.meta.DataDir) {
		return true
	}
	active := st.bindings[stashKey{scope.League, g.Cols, hash}]
	return active == "" || active == name
}

func tradeStashView(b stashBook, unit, active string, g invscan.Grid, threshold float64) StashView {
	last := b.History[len(b.History)-1]
	v := StashView{Grid: g, Unit: "ex", Recorded: last.At, Unknown: last.Unknown}
	rate := 1.0
	switch unit {
	case "divine":
		v.Unit, rate = "div", b.DivineEx
	case "chaos":
		v.Unit, rate = "chaos", b.ChaosEx
	}
	if rate <= 0 {
		v.Message = "prices"
		return v
	}
	v.Total = last.Ex / rate
	if last.Delta != nil {
		d := *last.Delta / rate
		v.Delta = &d
	}
	for _, tab := range last.Tabs {
		v.Tabs = append(v.Tabs, stashItem{Name: tab.Name, Value: tab.Ex / rate})
	}
	totals := map[string]stashItem{}
	for _, p := range b.Items {
		if p.Source == "unknown" {
			continue
		}
		value := p.ValueEx / rate
		it := totals[p.Name]
		it.Name = p.Name
		it.Count += p.Count
		it.Value += value
		totals[p.Name] = it
		if active == p.Tab && threshold > 0 && value >= threshold && p.X >= 0 && p.Y >= 0 && p.W > 0 && p.H > 0 && p.X+p.W <= g.Cols && p.Y+p.H <= g.Rows {
			v.Marks = append(v.Marks, stashMark{Col: p.X, Row: p.Y, W: p.W, H: p.H, Value: value})
		}
	}
	for _, it := range totals {
		v.Items = append(v.Items, it)
	}
	sort.Slice(v.Items, func(i, j int) bool {
		a, b := v.Items[i], v.Items[j]
		if a.Value == b.Value {
			return a.Name < b.Name
		}
		return a.Value > b.Value
	})
	v.Items = v.Items[:min(5, len(v.Items))]
	return v
}
