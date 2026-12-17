package app

import (
	"context"
	"image"
	"sort"
	"sync/atomic"
	"time"

	"poe2filter/internal/edition"
	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

type catalogReader interface {
	Load(context.Context) (overlay.Catalog, error)
}
type stashDependencies struct {
	eventOutput
	priceData
	stashScreen
	box          func(string) *gameBox
	gameLanguage func() string
}
type StashService struct {
	stashDependencies
	settings       settingsAccess
	overlayClient  stashTrade
	overlayCatalog catalogReader
	dataDir        string
	highlight      saleHighlight
	reader         screenReader
	stash          stashState
	stashDisplay   *sharedStashDisplay
	publicStash    publicStashState
}

func newStashService(dir string, deps stashDependencies, settings settingsAccess, client stashTrade, catalog catalogReader, display *sharedStashDisplay) *StashService {
	return &StashService{dataDir: dir, stashDependencies: deps, settings: settings, overlayClient: client, overlayCatalog: catalog, stashDisplay: display}
}

type stashScreen interface {
	captureSource() captureSource
	beginRead(*screenReader, readOptions) (*screenRead, error)
	invScanMatcher(int) *invscan.Matcher
	ensureScanIcons()
	scanIconsReady() bool
}
type stashTrade interface {
	Edition() edition.Edition
	Host() string
	League() string
	PublicReader() *trade.Client
}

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
	expires                      time.Time
	heading                      uint64
	headingKnown, headingChecked bool
	cache                        invscan.GridCache
	cell                         int
	history                      map[stashKey]stashRecord
	view                         StashView
	// cellCard is the whisper card whose sale cell the last read showed,
	// until cellExpires.
	cellCard    int
	cellExpires time.Time
}

func (s *StashService) GetStashView() StashView {
	d := s.stashDisplay
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.until.IsZero() {
		return d.view
	}
	return s.stash.view
}

// stashLoop keeps the stash card and the sale cell from outstaying their
// read. It never reads the screen: GGG's third-party policy allows one read
// of the screen per manual key press, so the stash is read only by
// scanStash, on the stash shortcut.
func (s *StashService) stashLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.stashSchedule(time.Now())
			s.hideStaleStash(time.Now())
		}
	}
}

// hideStaleStash hides the stash card once its time is over, and the sale
// cell once its whisper card is gone or its time is over, or either when
// the game leaves the front or the feature is turned off.
func (s *StashService) hideStaleStash(now time.Time) {
	display := s.stashDisplay
	if !display.mu.TryLock() {
		return
	}
	defer display.mu.Unlock()
	settings := s.settings.Get()
	away := s.captureSource().foregroundGame() == 0
	if w := s.box("stash"); w != nil && w.IsVisible() && !display.reserved(now) &&
		(away || !settings.Enabled || !now.Before(s.stash.expires)) {
		w.Hide()
	}
	if c := s.box("sale-cell"); c != nil && c.IsVisible() {
		card := s.highlight.current()
		if away || !settings.TradeWhispers.Enabled || card.ID == 0 || card.ID != s.stash.cellCard || !now.Before(s.stash.cellExpires) {
			c.Hide()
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

// scanStash reads the stash panel once, on the stash shortcut: the card
// with the tab's worth, and the cell of the selected trade whisper's item.
func (s *StashService) scanStash() {
	st, w := &s.stash, s.box("stash")
	if w == nil {
		return
	}
	display := s.stashDisplay
	display.mu.Lock()
	defer display.mu.Unlock()
	settings := s.settings.Get()
	now := time.Now()
	src := s.captureSource()
	hwnd := src.foregroundGame()
	card := s.highlight.current()
	cellWindow := s.box("sale-cell")
	highlight := settings.TradeWhispers.Enabled && card.ID != 0 && cellWindow != nil
	if (!settings.Enabled && !highlight) || hwnd == 0 {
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
	frame, err := s.beginRead(&s.reader, readOptions{foreground: true})
	if err != nil {
		return
	}
	defer frame.close()
	client := frame.client
	publish := func(v StashView) {
		display.release()
		v.At = now.UnixMilli()
		st.view = v
		if s.eventsAvailable() {
			s.emit("stash-view", v)
		}
		w.show(client)
		st.expires = now.Add(invScanShowFor)
		if v.Message != "" {
			st.expires = now.Add(invScanNoticeFor)
		}
	}
	atHome := src.atHome(hwnd)
	if !atHome && !highlight {
		if settings.Enabled {
			publish(StashView{Message: "home"})
		}
		return
	}
	height := client.Dy()
	// One picture for both kinds of tab: a key press reads the screen once.
	panel := invscan.StashArea(height)
	area := panel
	if settings.Enabled && atHome {
		area = area.Union(invscan.SpecialArea(client.Dx(), client.Dy()))
	}
	if area = area.Add(client.Min); !area.In(client) {
		return
	}
	img, err := frame.picture(area, nil)
	if err != nil {
		if settings.Enabled {
			publish(StashView{Message: "error"})
		}
		return
	}
	pic := invscan.FromImage(img, panel)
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
		if rect, valid := saleCell(grid, side, target.X, target.Y); valid && s.matchesBoundTab(settings, grid, invscan.StashTabHash(pic, height), target.Tab) && src.foregroundGame() == hwnd {
			cellWindow.show(rect.Add(client.Min))
			shownCell = s.highlight.current().ID == card.ID
			st.cellCard, st.cellExpires = card.ID, now.Add(invScanShowFor)
		}
	}
	if !settings.Enabled {
		return
	}
	if !atHome {
		publish(StashView{Message: "home"})
		return
	}
	if !ok {
		// A special tab (currency, essences, ...) has fixed slots, no grid.
		if v, found, loading := s.specialTabIn(img, client); found {
			publish(v)
			return
		} else if loading {
			publish(StashView{Message: "loading"})
			return
		}
		publish(StashView{Message: "unsupported"})
		return
	}
	st.heading, st.headingKnown, st.headingChecked = invscan.StashHeadingHash(pic, height), true, true
	st.tabHash = invscan.StashTabHash(pic, height)
	if v, ok := s.publicStashView(settings, g, st.tabHash, true); ok {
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
	snap := s.prices()
	view, ex, rate := stashValue(cells, snap, s.valueUnit(), settings.StashThreshold)
	view.Grid = g
	if src.foregroundGame() != hwnd || !src.atHome(hwnd) {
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
// moving game world. The scan holds stashDisplay.mu throughout the frame.
func (s *StashService) stashHeaderVisible(pic invscan.Img, img *image.RGBA, height int) bool {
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

// specialTabIn looks for a special tab in img, the client's top left corner.
func (s *StashService) specialTabIn(img *image.RGBA, client image.Rectangle) (StashView, bool, bool) {
	area := invscan.SpecialArea(client.Dx(), client.Dy())
	if area.Empty() {
		return StashView{}, false, false
	}
	view, ok, loading := s.readSpecialTab(img.SubImage(area).(*image.RGBA), client, s.valueUnit())
	if !ok {
		return view, false, loading
	}
	s.localizeStashItems(&view)
	return view, true, false
}

// localizeStashItems writes the card's item names in the game's language.
func (s *StashService) localizeStashItems(view *StashView) {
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

// saleCell maps the whisper's one-based coordinates into physical client pixels.
// A remembered side also prevents painting a target on the wrong grid size.
func saleCell(g invscan.Grid, side, x, y int) (image.Rectangle, bool) {
	if (side != 0 && side != g.Cols) || x < 1 || y < 1 || x > g.Cols || y > g.Rows {
		return image.Rectangle{}, false
	}
	return g.Rect(x-1, y-1), true
}

// The stash reader can snapshot the selected sale without locking the whisper list.
type saleHighlight struct {
	card atomic.Pointer[TradeWhisperCard]
}

func (h *saleHighlight) current() TradeWhisperCard {
	if c := h.card.Load(); c != nil {
		return *c
	}
	return TradeWhisperCard{}
}
func (h *saleHighlight) clear() { h.card.Store(nil) }
func (h *saleHighlight) selectFrom(cards []TradeWhisperCard, id int) {
	for _, c := range cards {
		if c.ID == id && c.Whisper.HasPosition {
			h.card.Store(&c)
			return
		}
	}
	h.clear()
}

// Called under the whisper list mutex whenever cards are removed or replaced.
func (h *saleHighlight) retain(cards []TradeWhisperCard) {
	if selected := h.card.Load(); selected != nil {
		for _, c := range cards {
			if c.ID == selected.ID {
				return
			}
		}
		h.clear()
	}
}
