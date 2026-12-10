package app

import (
	"context"
	"image"
	"log"
	"math"
	"sync"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// ritualKind marks the stash window's view as the Ritual window's prices.
const ritualKind = "ritual"

// ritualShowFor is how long the Ritual prices stay over the game; a click,
// Escape or another press of the shortcut hides them sooner (buying an
// item changes the window).
const ritualShowFor = 45 * time.Second

// ritualCostsFor is how long tribute costs read off tooltips are kept for
// the window they were read in.
const ritualCostsFor = 20 * time.Minute

// ritualCost is what a tooltip told about the item at one place.
type ritualCost struct {
	name string // English
	cost int
}

// ritualState remembers the tribute costs read off tooltips while one
// Ritual window is open, by grid place: the costs are not written on the
// grid, so each press of the shortcut with the pointer on an item adds
// that item's cost. Another grid place or a pause forgets them.
type ritualState struct {
	mu    sync.Mutex
	grid  invscan.Grid
	at    time.Time
	costs map[[2]int]ritualCost
}

// costsFor returns the costs remembered for grid g, emptied when the grid
// moved (another window or resolution) or the last read is long past.
func (r *ritualState) costsFor(g invscan.Grid, now time.Time) map[[2]int]ritualCost {
	if r.costs == nil || now.Sub(r.at) > ritualCostsFor || math.Abs(r.grid.X-g.X) > g.Cell/2 || math.Abs(r.grid.Y-g.Y) > g.Cell/2 {
		r.costs = map[[2]int]ritualCost{}
	}
	r.grid, r.at = g, now
	return r.costs
}

// captureRitual reads the Ritual reward window once: every item of its
// grid by its icon and stack, the tooltip of the item under the pointer
// for its tribute cost, and the tribute at hand; then lays each item's
// worth and rank over the game in the stash window. Pressed again while
// they show, it hides them.
func (s *AppService) captureRitual() {
	s.overlayMu.RLock()
	settings := s.overlaySettings
	s.overlayMu.RUnlock()
	w := s.boxes["stash"]
	if !settings.Enabled || w == nil {
		return
	}
	st := &s.stashDisplay
	st.mu.Lock()
	defer st.mu.Unlock()
	if w.IsVisible() && !st.until.IsZero() {
		w.Hide()
		st.release()
		return
	}
	now := time.Now()
	view, client := s.readRitual(settings, now)
	view.Kind = ritualKind
	view.At = now.UnixMilli()
	st.view = view
	st.until = now.Add(ritualShowFor)
	if view.Message != "" {
		st.until = now.Add(invScanNoticeFor)
	}
	st.generation++
	seq := st.generation
	s.app.Event.Emit("stash-view", view)
	if client.Empty() {
		return
	}
	w.show(client)
	go s.hideRitualOnClick(seq, st.until)
}

// hideRitualOnClick hides read seq at the next click or Escape, or when its
// time is up; a button already down when it appears counts once released.
func (s *AppService) hideRitualOnClick(seq uint64, until time.Time) {
	held := overlay.ClickOrEscape()
	for range time.Tick(30 * time.Millisecond) {
		st := &s.stashDisplay
		st.mu.Lock()
		current := st.generation == seq
		st.mu.Unlock()
		if !current {
			return
		}
		down := overlay.ClickOrEscape()
		if down && !held || time.Now().After(until) {
			st.mu.Lock()
			if st.generation == seq {
				s.boxes["stash"].Hide()
				st.release()
			}
			st.mu.Unlock()
			return
		}
		held = down
	}
}

// readRitual reads and prices the window; client is the game's client area
// (empty when the game is not found).
func (s *AppService) readRitual(settings overlay.Settings, now time.Time) (StashView, image.Rectangle) {
	frame, err := s.beginRead(&s.screen.ritual, readOptions{})
	if err != nil {
		return StashView{Message: "error", Tribute: -1}, image.Rectangle{}
	}
	defer frame.close()
	client := frame.client
	img, err := frame.picture(client, nil)
	if err != nil {
		log.Printf("ritual: capture: %v", err)
		return StashView{Message: "error", Tribute: -1}, image.Rectangle{}
	}
	pic := invscan.FromImage(img, img.Bounds())
	g, ok := invscan.DetectRitual(pic, client.Dy())
	if !ok {
		return StashView{Message: "ritualNotFound", Tribute: -1}, client
	}
	m := s.invScanMatcher(int(g.Cell + 0.5))
	if m == nil {
		s.ensureScanIcons()
		return StashView{Message: "loading", Tribute: -1}, client
	}
	cells := m.ReadGrid(pic, g)

	// The text: the hovered item's tooltip and the tribute at hand.
	loc := s.screenLocale()
	names := s.ritualNames(loc)
	note := ""
	if loc != nil && !overlay.OCRLanguageInstalled(overlay.OCRTags[loc.Lang]) {
		note = "ocrMissing"
	}
	tribute := -1
	var tip overlay.RitualTooltip
	tipAt, tipOK := [2]int{-1, -1}, false
	if lines, err := overlay.ReadScreenText(img); err != nil {
		log.Printf("ritual: screen text: %v", err)
	} else {
		bottom := g.Y + float64(g.Rows)*g.Cell
		tribute = overlay.ParseRitualTribute(lines, g.X, g.X+float64(g.Cols)*g.Cell, bottom)
		if cx, cy, ok := frame.source.cursor(); ok {
			x, y := float64(cx-client.Min.X), float64(cy-client.Min.Y)
			col, row := int(math.Floor((x-g.X)/g.Cell)), int(math.Floor((y-g.Y)/g.Cell))
			if col >= 0 && col < g.Cols && row >= 0 && row < g.Rows {
				if tip, tipOK = overlay.ParseRitualTooltip(lines, x, y, names); tipOK {
					tipAt = [2]int{col, row}
					if loc != nil {
						if en, ok := loc.EnglishName(tip.Name); ok {
							tip.Name = en
						}
					}
				}
			}
		}
	}
	s.ritual.mu.Lock()
	costs := s.ritual.costsFor(g, now)
	if tipOK && tip.Cost > 0 {
		costs[tipAt] = ritualCost{name: tip.Name, cost: tip.Cost}
	}
	known := make(map[[2]int]ritualCost, len(costs))
	for k, v := range costs {
		known[k] = v
	}
	s.ritual.mu.Unlock()

	snap := s.eng.Prices()
	view := ritualValue(cells, g, known, tribute, snap, s.eng.Config().MinValueUnit)
	view.Note = note
	s.localizeStashItems(&view)
	return view, client
}

// ritualNames are the item names a tooltip title may show: the currency
// catalog's, in the game's language and in English.
func (s *AppService) ritualNames(loc *overlay.Locale) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	catalog, err := s.overlayCatalog.Load(ctx)
	if err != nil {
		return nil
	}
	var names []string
	for _, c := range catalog.Currencies {
		names = append(names, c.Text)
	}
	if loc != nil {
		names = append(loc.NamesFor(names), names...)
	}
	return names
}

// ritualValue prices the window's items and ranks them for the tribute:
// each item's worth (its stack's), the rank among those to buy now (worth
// per tribute where a tooltip told the cost), the rank among those to defer
// (costing more than the tribute at hand), and the window's total. costs
// are the tooltip reads by grid place; a cell the icons did not name takes
// the tooltip's name.
func ritualValue(cells []invscan.Cell, g invscan.Grid, costs map[[2]int]ritualCost, tribute int, snap *prices.Snapshot, unit string) StashView {
	v := StashView{Kind: ritualKind, Tribute: tribute, Grid: g}
	var rate float64
	v.Unit, rate = stashUnit(snap, unit)
	if snap == nil || rate <= 0 {
		v.Message = "prices"
		return v
	}
	type priced struct {
		slot stashSlot
		ex   float64
	}
	var all []priced
	items := map[string]stashItem{}
	total := 0.0
	for _, c := range cells {
		place := [2]int{c.Col, c.Row}
		r := g.Rect(c.Col, c.Row)
		slot := stashSlot{X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy(), Count: 1}
		name := ""
		if c.Icon >= 0 {
			if e, ok := pricedEntry(c, snap); ok {
				name = e.Name
				slot.Count, slot.Unsure = max(1, c.Stack), c.Unsure
			}
		}
		tip, read := costs[place]
		if name == "" && read {
			name = tip.name
		}
		if read && (tip.name == "" || tip.name == name) {
			slot.Cost = tip.cost
		}
		slot.Name = name
		ex := 0.0
		if q := overlay.QuoteCurrency(snap, name); name != "" && q.Found {
			ex = q.ValueEx * float64(slot.Count)
		}
		if ex <= 0 {
			if c.Icon >= 0 || name != "" {
				v.Unknown++
			}
			if name == "" {
				continue // gear and other items off the price list: no label
			}
		}
		slot.Value = ex / rate
		total += ex
		if ex > 0 {
			it := items[name]
			it.Name, it.Count, it.Value = name, it.Count+slot.Count, it.Value+slot.Value
			items[name] = it
		}
		all = append(all, priced{slot, ex})
	}
	rankIn := make([]overlay.RitualItem, len(all))
	for i, p := range all {
		rankIn[i] = overlay.RitualItem{ValueEx: p.ex, Cost: p.slot.Cost}
	}
	ranks := overlay.RankRitual(rankIn, tribute)
	for i, p := range all {
		p.slot.Rank, p.slot.DeferRank = ranks[i].Rank, ranks[i].DeferRank
		p.slot.PerTribute = ranks[i].PerTribute / rate
		v.Slots = append(v.Slots, p.slot)
	}
	for _, it := range items {
		v.Items = append(v.Items, it)
	}
	sortStashItems(v.Items)
	if len(v.Items) > 5 {
		v.Items = v.Items[:5]
	}
	v.Total = total / rate
	return v
}
