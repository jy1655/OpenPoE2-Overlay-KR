package app

import (
	"context"
	"image"
	"sort"
	"sync"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

type stashItem struct {
	Name  string
	Count int
	Value float64
}
type stashMark struct {
	Col, Row, W, H int
	Value          float64
}
type StashView struct {
	Recorded      int64
	Tabs          []stashItem
	Items         []stashItem
	Marks         []stashMark
	Grid          invscan.Grid
	Unit, Message string
	Total         float64
	Unknown       int
	At            int64
	Delta         *float64
	// Kind is a special stash tab's kind (invscan.SpecialKinds) or
	// "ritual" for the Ritual window; "" for a normal tab. Slots are its
	// priced places. Tribute is the Ritual window's tribute at hand (-1:
	// not read); Note a hint shown under the card ("ocrMissing": Windows
	// has no recognizer for the game's language).
	Kind    string
	Slots   []stashSlot
	Tribute int
	Note    string
}

type stashKey struct {
	League string
	Side   int
	Header uint64
}
type stashRecord struct {
	at time.Time
	ex float64
}
type stashState struct {
	tabHash                      uint64
	mu                           sync.Mutex
	next, expires                time.Time
	heading                      uint64
	headingKnown, headingChecked bool
	cache                        invscan.GridCache
	cell                         int
	history                      map[stashKey]stashRecord
	view                         StashView
}

func (s *AppService) GetStashView() StashView {
	s.stash.mu.Lock()
	defer s.stash.mu.Unlock()
	return s.stash.view
}

const stashInterval = 3 * time.Second

func (st *stashState) due(now time.Time, manual bool) bool {
	if !manual && now.Before(st.next) {
		return false
	}
	st.next = now.Add(stashInterval)
	return true
}

func (s *AppService) stashLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.stashSchedule(time.Now())
			s.scanStash(false)
		}
	}
}

func stashAtHome(hwnd uintptr) bool {
	// Resolve the foreground client's own log when both editions are installed.
	path := overlay.GameLogPath(hwnd)
	if path == "" {
		return false
	}
	area, ok := overlay.CurrentArea(path)
	return ok && area.Rest()
}

func (s *AppService) scanStash(manual bool) {
	st, w := &s.stash, s.stashWindow
	if w == nil {
		return
	}
	if manual {
		st.mu.Lock()
	} else if !st.mu.TryLock() {
		return
	}
	defer st.mu.Unlock()
	s.overlayMu.RLock()
	settings := s.overlaySettings
	s.overlayMu.RUnlock()
	now := time.Now()
	if !manual && st.view.Kind == ritualKind && now.Before(st.expires) {
		// The Ritual window's prices stay until clicked away or timed out
		// (captureRitual); the stash watcher leaves them alone.
		return
	}
	hwnd := overlay.ForegroundWindow()
	card := s.selectedWhisper()
	cellWindow := s.saleCellWindow
	highlight := settings.TradeWhispers.Enabled && card.ID != 0 && cellWindow != nil
	if (!settings.Enabled && !highlight) || !overlay.IsGameWindow(hwnd) {
		if s.saleCellWindow != nil && s.saleCellWindow.IsVisible() {
			s.saleCellWindow.Hide()
		}
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	if !settings.Enabled && w.IsVisible() {
		w.Hide()
	}
	checkVisible := !manual && !settings.StashAuto
	validateValue := checkVisible && w.IsVisible() && st.view.Grid.Cols != 0 && now.Before(st.expires)
	if checkVisible && w.IsVisible() && !now.Before(st.expires) {
		w.Hide()
	}
	valueDue := settings.Enabled && !checkVisible && st.due(now, manual)
	if !validateValue && !valueDue && !highlight {
		return
	}
	shownCell := false
	if highlight {
		defer func() {
			if !shownCell && cellWindow.IsVisible() {
				cellWindow.Hide()
			}
		}()
	}
	client, ok := overlay.GameClient()
	if !ok {
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	publish := func(v StashView) {
		v.At = now.UnixMilli()
		st.view = v
		s.app.Event.Emit("stash-view", v)
		showOver(w, client)
		giveFocusBack(w)
		st.expires = now.Add(invScanShowFor)
		if v.Message != "" {
			st.expires = now.Add(invScanNoticeFor)
		}
	}
	atHome := stashAtHome(hwnd)
	if !atHome && !highlight {
		if manual && settings.Enabled {
			publish(StashView{Message: "home"})
		} else if w.IsVisible() {
			w.Hide()
		}
		return
	}
	height := client.Dy()
	area := invscan.StashArea(height).Add(client.Min)
	if !area.In(client) {
		return
	}
	// On older Windows versions the window cannot be excluded from screen
	// capture. Hide it for the frame so labels cannot be read as stack counts.
	if w.IsVisible() && !overlay.ExcludeFromCapture(uintptr(w.NativeWindow()), true) {
		w.Hide()
	}
	if highlight && cellWindow.IsVisible() && !overlay.ExcludeFromCapture(uintptr(cellWindow.NativeWindow()), true) {
		cellWindow.Hide()
	}
	back := s.boxesOutOfRead(area)
	img, err := overlay.CaptureScreenRect(area)
	back()
	if err != nil {
		if manual && settings.Enabled {
			publish(StashView{Message: "error"})
		} else {
			w.Hide()
		}
		return
	}
	pic := invscan.FromImage(img, img.Bounds())
	g, ok := invscan.DetectStash(pic, height)
	if highlight {
		target := card.Whisper
		side := settings.TradeWhispers.TabSides[target.Tab]
		grid := g
		// A manually chosen grid can still be placed when a full tab hides
		// its separators. Require the stash title before using this fallback.
		if !ok && (side == 12 || side == 24) {
			if s.stashHeaderVisible(pic, img, height) {
				grid = invscan.Align(pic, invscan.StashGuess(height, side))
			}
		}
		if rect, valid := saleCell(grid, side, target.X, target.Y); valid && s.matchesBoundTab(settings, grid, invscan.StashTabHash(pic, height), target.Tab) && overlay.ForegroundWindow() == hwnd {
			showOver(cellWindow, rect.Add(client.Min))
			giveFocusBack(cellWindow)
			shownCell = s.selectedWhisper().ID == card.ID
		}
	}
	if !atHome {
		if manual && settings.Enabled {
			publish(StashView{Message: "home"})
		} else if w.IsVisible() {
			w.Hide()
		}
		return
	}
	if !validateValue && !valueDue {
		return
	}
	if checkVisible {
		if !ok || g.Cols != st.view.Grid.Cols || st.tabHash != invscan.StashTabHash(pic, height) || overlay.ForegroundWindow() != hwnd {
			w.Hide()
		} else if !w.IsVisible() {
			showOver(w, client)
			giveFocusBack(w)
		}
		return
	}
	if !ok {
		known := !manual && s.stashHeaderVisible(pic, img, height)
		if manual || known {
			// A special tab (currency, essences, ...) has fixed slots, no grid.
			if v, found, loading := s.captureSpecialTab(client, settings); found {
				publish(v)
				return
			} else if loading {
				publish(StashView{Message: "loading"})
				return
			}
			publish(StashView{Message: "unsupported"})
		} else if w.IsVisible() {
			w.Hide()
		}
		return
	}
	st.heading, st.headingKnown, st.headingChecked = invscan.StashHeadingHash(pic, height), true, true
	st.tabHash = invscan.StashTabHash(pic, height)
	if v, ok := s.publicStashView(settings, g, st.tabHash, manual); ok {
		publish(v)
		return
	}
	cell := int(g.Cell + .5)
	m := s.invScanMatcher(cell)
	if m == nil {
		s.ensureScanIcons()
		publish(StashView{Message: "loading"})
		return
	}
	if st.cell != cell {
		st.cell = cell
		st.cache = invscan.GridCache{}
	}
	cells := m.ReadGridCached(pic, g, &st.cache)
	snap := s.eng.Prices()
	view, ex, rate := stashValue(cells, snap, s.eng.Config().MinValueUnit, settings.StashThreshold)
	view.Grid = g
	if overlay.ForegroundWindow() != hwnd || !stashAtHome(hwnd) {
		w.Hide()
		return
	}
	if loc := overlay.LocaleByLang(s.gameLanguage()); loc != nil {
		for i, item := range view.Items {
			if names := loc.NamesFor([]string{item.Name}); len(names) > 0 {
				sort.Strings(names)
				view.Items[i].Name = names[0]
			}
		}
	}
	key := stashKey{s.overlayClient.League(), g.Cols, invscan.StashTabHash(pic, height)}
	if view.Message == "" {
		view.Delta = st.record(key, now, ex, rate)
	}
	publish(view)
}

// Only run OCR once on a stable heading. A closed stash usually shows a
// moving game world. The scan holds stash.mu throughout the frame.
func (s *AppService) stashHeaderVisible(pic invscan.Img, img *image.RGBA, height int) bool {
	st := &s.stash
	heading := invscan.StashHeadingHash(pic, height)
	if st.heading != heading {
		st.heading, st.headingChecked, st.headingKnown = heading, false, false
	} else if !st.headingChecked {
		st.headingKnown = overlay.StashTitle(img.SubImage(invscan.StashHeading(height)).(*image.RGBA), s.gameLanguage())
		st.headingChecked = true
	}
	return st.headingKnown
}

// captureSpecialTab reads the stash panel's part of the client for a
// special tab, the overlay's own windows kept out of the picture.
func (s *AppService) captureSpecialTab(client image.Rectangle, settings overlay.Settings) (StashView, bool, bool) {
	area := invscan.SpecialArea(client.Dx(), client.Dy())
	if area.Empty() {
		return StashView{}, false, false
	}
	area = area.Add(client.Min)
	back := s.boxesOutOfRead(area)
	img, err := overlay.CaptureScreenRect(area)
	back()
	if err != nil {
		return StashView{}, false, false
	}
	view, ok, loading := s.readSpecialTab(img, client, s.eng.Config().MinValueUnit)
	if !ok {
		return view, false, loading
	}
	s.localizeStashItems(&view)
	return view, true, false
}

// localizeStashItems writes the card's item names in the game's language.
func (s *AppService) localizeStashItems(view *StashView) {
	loc := overlay.LocaleByLang(s.gameLanguage())
	if loc == nil {
		return
	}
	local := func(name string) string {
		if names := loc.NamesFor([]string{name}); len(names) > 0 {
			sort.Strings(names)
			return names[0]
		}
		return name
	}
	for i := range view.Items {
		view.Items[i].Name = local(view.Items[i].Name)
	}
	for i := range view.Slots {
		if view.Slots[i].Name != "" {
			view.Slots[i].Name = local(view.Slots[i].Name)
		}
	}
}

func (st *stashState) record(key stashKey, now time.Time, ex, rate float64) *float64 {
	var delta *float64
	if st.history == nil {
		st.history = make(map[stashKey]stashRecord)
	}
	if prev, ok := st.history[key]; ok {
		d := (ex - prev.ex) / rate
		delta = &d
	}
	if _, exists := st.history[key]; !exists && len(st.history) >= 256 {
		var oldest stashKey
		var at time.Time
		for k, r := range st.history {
			if at.IsZero() || r.at.Before(at) {
				oldest, at = k, r.at
			}
		}
		delete(st.history, oldest)
	}
	st.history[key] = stashRecord{now, ex}
	return delta
}

// Work in ex until presentation, just as Alt+I does. A missing rate or
// price never turns an unread cell into a zero-valued stack.
func stashValue(cells []invscan.Cell, snap *prices.Snapshot, unit string, threshold float64) (StashView, float64, float64) {
	v := StashView{Unit: "ex"}
	rate := 1.0
	q := overlay.QuoteCurrency(snap, "Exalted Orb")
	switch unit {
	case "divine":
		v.Unit, rate = "div", q.DivineEx
	case "chaos":
		v.Unit, rate = "chaos", q.ChaosEx
	}
	if snap == nil || rate <= 0 {
		v.Message = "prices"
		return v, 0, rate
	}
	items := map[string]stashItem{}
	total := 0.0
	for _, c := range cells {
		if c.Icon < 0 || c.Unsure {
			v.Unknown++
			continue
		}
		e, ok := pricedEntry(c, snap)
		if !ok {
			v.Unknown++
			continue
		}
		quote := overlay.QuoteCurrency(snap, e.Name)
		if !quote.Found {
			v.Unknown++
			continue
		}
		ex := quote.ValueEx * float64(c.Stack)
		value := ex / rate
		total += ex
		item := items[e.Name]
		item.Name = e.Name
		item.Count += c.Stack
		item.Value += value
		items[e.Name] = item
		if threshold > 0 && value >= threshold {
			v.Marks = append(v.Marks, stashMark{Col: c.Col, Row: c.Row, W: 1, H: 1, Value: value})
		}
	}
	for _, item := range items {
		v.Items = append(v.Items, item)
	}
	sort.Slice(v.Items, func(i, j int) bool {
		a, b := v.Items[i], v.Items[j]
		if a.Value == b.Value {
			return a.Name < b.Name
		}
		return a.Value > b.Value
	})
	if len(v.Items) > 5 {
		v.Items = v.Items[:5]
	}
	v.Total = total / rate
	return v, total, rate
}
