package app

import (
	"context"
	"image"
	"log"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/lootlog"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// invScanShowFor is how long the inventory's worth stays over the game; a
// click anywhere, Escape or another press of the shortcut hides it sooner.
const invScanShowFor = 30 * time.Second

// invScanNoticeFor is how long a notice ("open the inventory") stays up.
const invScanNoticeFor = 3 * time.Second

// invScanSettle is how long the game takes to drop an item's tooltip once
// the pointer leaves it, before the screen is read.
const invScanSettle = 90 * time.Millisecond

// InvScanRow is one item of the inventory as the worth card lists it: how
// many there are in all its stacks, one's worth and theirs (Exalted), and
// the loot filter's colours for that worth (as in the Expedition labels).
type InvScanRow struct {
	Name    string  `json:"name"`
	Count   int     `json:"count"`
	EachEx  float64 `json:"eachEx"`
	TotalEx float64 `json:"totalEx"`
	Bg      string  `json:"bg"`
	Color   string  `json:"color"`
	Border  string  `json:"border"`
}

// InvScanView is what the worth card shows. Right and Top place it in the
// game's client area (physical pixels): its right edge left of the
// inventory panel. Off is the filled cells holding items not on the price
// list's exchange (gear, tablets, waystones); Unsure the cells whose item
// or count could not be told for sure (left out of the total, or counted
// as read); Unpriced the listed items the price list has no worth for.
// Message is "loading" (icons still downloading), "closed" (no inventory
// on the screen), "button" (a mouse button held), "error", or "".
type InvScanView struct {
	Rows     []InvScanRow `json:"rows"`
	TotalEx  float64      `json:"totalEx"`
	DivineEx float64      `json:"divineEx"`
	Off      int          `json:"off"`
	Unsure   int          `json:"unsure"`
	// Doubts are the cells counted in Unsure, where they are and why.
	Doubts   []lootlog.Doubt `json:"doubts"`
	Unpriced int             `json:"unpriced"`
	Message  string          `json:"message"`
	// Map is the map this read closed a run of (nil: none); Base tells the
	// read was kept as the next map's base (made in a hideout or town);
	// InMap that it was made in a map, and kept for nothing.
	Map   *InvScanMap `json:"map"`
	Base  bool        `json:"base"`
	InMap bool        `json:"inMap"`
	Right float64     `json:"right"`
	Top   float64     `json:"top"`
	Scale float64     `json:"scale"`
	Seq   int         `json:"seq"`
}

type invScanState struct {
	mu       sync.Mutex
	icons    []invscan.Icon
	loading  bool
	matchers map[int]*invscan.Matcher
	view     InvScanView
	timer    *time.Timer
	// doubtsKept are the doubtful cells whose pictures the last read kept.
	doubtsKept map[string]bool
}

func (s *AppService) invScanMode() (string, bool) {
	st := s.settings.Get()
	return st.InventoryScan, st.Enabled
}

// GetInvScanView returns the card last read, for a window that opens after
// the read.
func (s *AppService) GetInvScanView() InvScanView {
	s.invScan.mu.Lock()
	defer s.invScan.mu.Unlock()
	return s.invScan.view
}

// loadInvScanIcons downloads the exchange items' icons (once; later from
// disk) when the inventory scan is on, in the background.
func (s *AppService) loadInvScanIcons() {
	mode, enabled := s.invScanMode()
	if !enabled || mode == overlay.ScanOff {
		return
	}
	s.ensureScanIcons()
}

func (s *AppService) ensureScanIcons() {
	s.invScan.mu.Lock()
	if s.invScan.loading || len(s.invScan.icons) > 0 {
		s.invScan.mu.Unlock()
		return
	}
	s.invScan.loading = true
	s.invScan.mu.Unlock()
	go func() {
		defer func() {
			s.invScan.mu.Lock()
			s.invScan.loading = false
			s.invScan.mu.Unlock()
		}()
		ctx := context.Background()
		catalog, err := s.overlayCatalog.Load(ctx)
		if err != nil {
			log.Printf("inventory scan: catalog: %v", err)
			return
		}
		var sources []invscan.Source
		for _, c := range catalog.Currencies {
			if invscan.InScope(c.Group) {
				sources = append(sources, invscan.Source{Entry: invscan.Entry{ID: c.ID, Name: c.Text, Group: c.Group}, URL: c.Image})
			}
		}
		cache := invscan.IconCache{Dir: filepath.Join(s.meta.DataDir, "data", "icons"), Workers: 2, Pause: 50 * time.Millisecond}
		icons, err := cache.Load(ctx, sources)
		if err != nil {
			log.Printf("inventory scan: icons: %v", err)
		}
		s.invScan.mu.Lock()
		s.invScan.icons = icons
		s.invScan.matchers = map[int]*invscan.Matcher{}
		s.invScan.mu.Unlock()
	}()
}

// matcher is the icon matcher for cells of the given side.
func (s *AppService) invScanMatcher(cell int) *invscan.Matcher {
	s.invScan.mu.Lock()
	defer s.invScan.mu.Unlock()
	if len(s.invScan.icons) == 0 {
		return nil
	}
	if m, ok := s.invScan.matchers[cell]; ok {
		return m
	}
	m := invscan.NewMatcher(s.invScan.icons, cell)
	s.invScan.matchers[cell] = m
	return m
}

// captureInventory reads the inventory off the screen once and shows its
// currency's worth over the game; pressed again while that shows, it hides
// it. The pointer is moved off the inventory for the moment the screen is
// read (an item's tooltip would hide the cells behind it) and put back.
func (s *AppService) captureInventory() {
	mode, enabled := s.invScanMode()
	if !enabled || mode == overlay.ScanOff || s.boxes["inventory"] == nil {
		return
	}
	if s.boxes["inventory"].IsVisible() {
		s.boxes["inventory"].Hide()
		return
	}
	frame, err := s.beginRead(&s.screen.inventory, readOptions{foreground: true})
	if err != nil {
		return
	}
	defer frame.close()
	s.showInvScan(s.readInventory(frame), frame.client)
}

func (s *AppService) readInventory(frame *screenRead) InvScanView {
	client := frame.client
	geometry := inventoryGeometryFor(client)
	guess := geometry.guess
	view := InvScanView{Right: geometry.right, Top: geometry.top, Scale: geometry.scale}
	if frame.source.mouseDown() {
		view.Message = "button"
		return view
	}
	m := s.invScanMatcher(int(guess.Cell + 0.5))
	if m == nil {
		s.loadInvScanIcons()
		view.Message = "loading"
		return view
	}

	readExp, readGold := s.readoutsOn()
	s.loot.placeLoot()
	readExp = readExp && s.loot.lootLog.InRest()
	img, err := s.grabInventory(frame, readExp)
	if err != nil {
		log.Printf("inventory scan: screen: %v", err)
		view.Message = "error"
		return view
	}
	pic := invscan.FromImage(img, img.Bounds())
	g := invscan.Align(pic, guess)
	if !invscan.Shown(pic, g) {
		view.Message = "closed"
		return view
	}
	if int(g.Cell+0.5) != int(guess.Cell+0.5) {
		if mm := s.invScanMatcher(int(g.Cell + 0.5)); mm != nil {
			m = mm
		}
	}
	s.priceInventory(&view, m.ReadGrid(pic, g))
	s.keepDoubtPictures(pic, g, view.Doubts)
	var read readout
	if readExp {
		read = expOf(img, client.Dx(), client.Dy())
	}
	if readGold {
		read.gold = goldOf(img, invscan.GoldRect(g), client.Dy())
	}
	s.loot.recordInventory(&view, read)
	return view
}

// readout is experience (with the total the next level takes) and gold read
// with the inventory (nil: not read).
type readout struct {
	exp, next, gold *int64
}

// readoutsOn tells whether experience and gold are read.
func (s *AppService) readoutsOn() (exp, gold bool) {
	st := s.settings.Get()
	return st.LootExp, st.LootGold
}

// expOf reads the experience off a picture of the game's client area, w횞h
// pixels, with the bar's tooltip showing.
func expOf(img *image.RGBA, w, h int) readout {
	if e, ok := overlay.ReadExperience(img, invscan.ExpRect(w, h), h); ok {
		return readout{exp: &e.Current, next: &e.Next}
	}
	log.Print("inventory scan: experience not read")
	return readout{}
}

// goldOf reads the gold off the part r of a picture, from a game client
// height pixels high.
func goldOf(img *image.RGBA, r image.Rectangle, height int) *int64 {
	if gold, ok := overlay.ReadGold(img, r, height); ok {
		return &gold
	}
	log.Print("inventory scan: gold not read")
	return nil
}

// grabInventory reads the game's client area with the pointer moved off the
// items (no tooltip then) and the boxes the app lays over the game kept out
// of the read: to the inventory's title, or with onBar to the experience
// bar, whose tooltip is read from the same picture.
func (s *AppService) grabInventory(frame *screenRead, onBar bool) (*image.RGBA, error) {
	client := frame.client
	return frame.picture(client, func() func() {
		x, y, ok := frame.source.cursor()
		if ok {
			p := inventoryGeometryFor(client).title
			if onBar {
				p = invscan.ExpPoint(client.Dx(), client.Dy()).Add(client.Min)
			}
			frame.source.moveCursor(p.X, p.Y)
		}
		time.Sleep(invScanSettle)
		return func() {
			if ok {
				frame.source.moveCursor(x, y)
			}
		}
	})
}

// priceInventory adds up the read cells by item: an icon shared by several
// items (an orb's tiers, a flux's levels) is told by the number written on
// the cell (invscan.Pick); worth comes from the loot filter's price list.
func (s *AppService) priceInventory(view *InvScanView, cells []invscan.Cell) {
	snap := s.eng.Prices()
	view.DivineEx = overlay.QuoteCurrency(snap, "Divine Orb").DivineEx
	style := s.expeditionStyler(snap)
	rows := map[string]*InvScanRow{}
	for _, c := range cells {
		if c.Icon < 0 {
			view.Off++
			continue
		}
		e, ok := pricedEntry(c, snap)
		if !ok {
			view.Unsure++
			view.Doubts = append(view.Doubts, lootlog.Doubt{Row: c.Row + 1, Col: c.Col + 1, Name: baseName(c.Entries), Count: c.Stack, Why: "item"})
			continue
		}
		if c.Unsure {
			// The item is sure, its count may be short of a figure.
			view.Unsure++
			view.Doubts = append(view.Doubts, lootlog.Doubt{Row: c.Row + 1, Col: c.Col + 1, Name: e.Name, Count: c.Stack, Why: "count"})
		}
		r := rows[e.Name]
		if r == nil {
			r = &InvScanRow{Name: e.Name}
			if q := overlay.QuoteCurrency(snap, e.Name); q.Found {
				r.EachEx = q.ValueEx
			}
			rows[e.Name] = r
		}
		r.Count += c.Stack
	}
	for _, r := range rows {
		r.TotalEx = r.EachEx * float64(r.Count)
		if r.EachEx <= 0 {
			view.Unpriced++
		}
		p := ExpeditionPrice{Name: r.Name, ValueEx: r.TotalEx}
		style(&p)
		r.Bg, r.Color, r.Border = p.Bg, p.Color, p.Border
		view.TotalEx += r.TotalEx
		view.Rows = append(view.Rows, *r)
	}
	sort.Slice(view.Rows, func(i, j int) bool {
		if view.Rows[i].TotalEx != view.Rows[j].TotalEx {
			return view.Rows[i].TotalEx > view.Rows[j].TotalEx
		}
		return view.Rows[i].Name < view.Rows[j].Name
	})
}

func pricedEntry(c invscan.Cell, snap *prices.Snapshot) (invscan.Entry, bool) {
	if e, ok := invscan.Pick(c.Entries, c.Marks); ok {
		return e, true
	}
	return onlyPriced(c.Entries, snap)
}

// onlyPriced is the one item of those sharing an icon that the price list
// knows, when the cell's figures do not tell them apart: Exceptional
// Verisium shares its picture with Mutated, Corrupted and Founders
// Verisium, which are not traded. With more than one priced (gem levels,
// orb tiers) it tells nothing.
func onlyPriced(entries []invscan.Entry, snap *prices.Snapshot) (invscan.Entry, bool) {
	var found invscan.Entry
	n := 0
	for _, e := range entries {
		if overlay.QuoteCurrency(snap, e.Name).Found {
			found = e
			n++
		}
	}
	return found, n == 1
}

// baseName names the items sharing an icon by the shortest of their names
// (the plain orb, not its Greater and Perfect tiers).
func baseName(entries []invscan.Entry) string {
	name := ""
	for _, e := range entries {
		if name == "" || len(e.Name) < len(name) {
			name = e.Name
		}
	}
	return name
}

// showInvScan shows view over the game's client area until a click, Escape,
// another press or the time runs out.
func (s *AppService) showInvScan(view InvScanView, client image.Rectangle) {
	s.invScan.mu.Lock()
	view.Seq = s.invScan.view.Seq + 1
	s.invScan.view = view
	if s.invScan.timer != nil {
		s.invScan.timer.Stop()
	}
	showFor := invScanShowFor
	if view.Message != "" {
		showFor = invScanNoticeFor
	}
	seq := view.Seq
	s.invScan.timer = time.AfterFunc(showFor, func() { s.hideInvScan(seq) })
	s.invScan.mu.Unlock()
	s.app.Event.Emit("invscan-view", view)
	s.boxes["inventory"].show(client)
	go s.hideInvScanOnClick(seq)
}

func (s *AppService) hideInvScan(seq int) {
	s.invScan.mu.Lock()
	current := s.invScan.view.Seq == seq
	s.invScan.mu.Unlock()
	if current && s.boxes["inventory"].IsVisible() {
		s.boxes["inventory"].Hide()
	}
}

// hideInvScanOnClick hides card seq at the next click or Escape; a button
// already down when it appears counts only once released.
func (s *AppService) hideInvScanOnClick(seq int) {
	held := overlay.ClickOrEscape()
	shown, start := false, time.Now()
	for range time.Tick(30 * time.Millisecond) {
		s.invScan.mu.Lock()
		current := s.invScan.view.Seq == seq
		s.invScan.mu.Unlock()
		visible := s.boxes["inventory"].IsVisible()
		shown = shown || visible
		if !current || !visible && (shown || time.Since(start) > time.Second) {
			return
		}
		down := overlay.ClickOrEscape()
		if down && !held {
			s.hideInvScan(seq)
			return
		}
		held = down
	}
}

func (s *AppService) subscribeInventory(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.Enabled != next.Enabled || old.InventoryScan != next.InventoryScan {
			s.loadInvScanIcons()
		}
	})
}
