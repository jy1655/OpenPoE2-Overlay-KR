package app

import (
	"context"
	"fmt"
	"image"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/collector"
	"poe2filter/internal/filter"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// expeditionShowFor bounds label lifetime even if the player gives no input.
const expeditionShowFor = 30 * time.Second

// expeditionNoticeFor is how long "no panel found" stays up.
const expeditionNoticeFor = 2 * time.Second

// ExpeditionPrice is one reward of the Runeshape panel as the labels show
// it. Y and H are the reward text's line in the game's client area, in
// physical pixels. ValueEx is the reward's worth (the unit's when the count
// is unknown), 0 when it has no price; Below marks a worth under the loot
// filter's threshold. Pending marks an uncut gem whose price is still being
// fetched. Bg, Color and Border are the loot filter's colours for an item of
// this worth (see valueStyle), as CSS; empty when no value group takes it.
type ExpeditionPrice struct {
	Name string `json:"name"`
	// Display is Name as the game's language writes it ("" in English).
	Display    string  `json:"display,omitempty"`
	Text       string  `json:"text"`
	Count      int     `json:"count"`
	CountKnown bool    `json:"countKnown"`
	ValueEx    float64 `json:"valueEx"`
	Below      bool    `json:"below"`
	Pending    bool    `json:"pending"`
	Bg         string  `json:"bg"`
	Color      string  `json:"color"`
	Border     string  `json:"border"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	W          float64 `json:"w"`
	H          float64 `json:"h"`
}

// ExpeditionView is what the label window shows: the rows, where the panel
// ends on the right (physical pixels of the game's client area) and the
// Divine rate for the amounts. Message is "notFound" when no panel was read,
// "error" when the screen could not be read. Seq changes with every read.
//
// The same read may find the Well of Souls window instead: Well are then its
// tier labels, PanelRight where its options' panel ends, WellSpan set when a
// tier depends on an item kind not known, and Message "wellReveal" before the
// options are revealed.
//
// League names the prices' league when it is not the current one (see
// engine.LeagueNote), for the labels to say whose prices they show. Every
// price of a view is of one league (priceLeague): the price list's.
type ExpeditionView struct {
	threshold   float64
	priceLeague string
	Rows        []ExpeditionPrice `json:"rows"`
	PanelRight  float64           `json:"panelRight"`
	DivineEx    float64           `json:"divineEx"`
	League      string            `json:"league"`
	Message     string            `json:"message"`
	Seq         int               `json:"seq"`
	Well        []WellLabel       `json:"well"`
	WellSpan    bool              `json:"wellSpan"`
}

type expeditionState struct {
	mu          sync.Mutex
	transition  sync.Mutex // orders native window and listener changes off the UI thread
	readMu      sync.Mutex // serialize OCR if the player cancels and reopens quickly
	view        ExpeditionView
	up, reading bool
	stopInput   func()
	timer       *time.Timer
	// gems are poe2scout's uncut gem prices by name (the shared price list
	// has none) for gemsLeague, fetched at gemsAt and reused a while.
	gems       map[string]float64
	gemsAt     time.Time
	gemsLeague string
	// client is the game's client area on the screen at the last read and
	// area the map it was read in: a click on a row is the reward chosen.
	client image.Rectangle
	area   overlay.Area
}

// uncutGemsFor is how long poe2scout's uncut gem prices are reused.
const uncutGemsFor = 30 * time.Minute

// GetExpeditionView returns the labels on screen, for a window that opens
// after the read; once they are hidden it returns no rows.
func (s *AppService) GetExpeditionView() ExpeditionView {
	s.expedition.mu.Lock()
	defer s.expedition.mu.Unlock()
	if !s.expedition.up {
		return ExpeditionView{Seq: s.expedition.view.Seq}
	}
	view := s.expedition.view
	view.Rows = slices.Clone(view.Rows)
	return view
}

// expeditionShowing reports whether the labels are up: not cleared, and their
// window on screen.
func (s *AppService) expeditionShowing() bool {
	s.expedition.mu.Lock()
	up := s.expedition.up
	s.expedition.mu.Unlock()
	return up && s.boxes["labels"] != nil && s.boxes["labels"].IsVisible()
}

// captureExpedition reads the Runeshape panel, or the Well of Souls window,
// once and lays the prices or tiers over the game; pressed again while they
// show, it hides them.
func (s *AppService) captureExpedition() {
	go s.toggleExpedition(overlay.ForegroundWindow())
}

func (s *AppService) toggleExpedition(hwnd uintptr) {
	e := &s.expedition
	e.transition.Lock()
	defer e.transition.Unlock()
	st := s.settings.Get()
	if !st.Enabled || s.boxes["labels"] == nil {
		return
	}
	e.mu.Lock()
	if e.up || e.reading || e.stopInput != nil {
		seq := e.view.Seq
		e.mu.Unlock()
		s.closeExpeditionLocked(seq, overlay.PanelDismissal{})
		return
	}
	if !overlay.IsGameWindow(hwnd) || overlay.ForegroundWindow() != hwnd {
		e.mu.Unlock()
		return
	}
	seq := e.view.Seq + 1
	e.view = ExpeditionView{Seq: seq}
	e.reading = true
	e.mu.Unlock()
	// Set up dismissal before OCR starts, so movement while it is reading
	// cannot leave prices over a panel the player has already closed.
	if !st.ExpeditionManualOnly {
		application.InvokeSync(func() {
			stop, err := overlay.WatchPanelDismiss(hwnd, func(input overlay.PanelDismissal) {
				e.mu.Lock()
				if e.view.Seq == seq {
					input.Left = input.Left && e.up
					e.reading = false
				}
				e.mu.Unlock()
				go s.closeExpedition(seq, input)
			})
			if err != nil {
				log.Printf("expedition: input listener: %v", err)
				return
			}
			e.stopInput = func() { application.InvokeSync(stop) }
		})
	}
	go s.showExpeditionRead(seq, hwnd)
}

func (s *AppService) showExpeditionRead(seq int, hwnd uintptr) {
	view, client, gems := s.readExpedition(seq, hwnd)
	var area overlay.Area
	if path, _ := s.gameLog.Load().(string); path != "" {
		area = overlay.LastMap(path)
	}
	e := &s.expedition
	e.transition.Lock()
	defer e.transition.Unlock()
	e.mu.Lock()
	if !e.reading || e.view.Seq != seq {
		e.mu.Unlock()
		return
	}
	e.reading = false
	view.Seq = seq
	e.view, e.client, e.area = view, client, area
	e.up = true
	e.mu.Unlock()
	if client.Empty() || overlay.ForegroundWindow() != hwnd {
		s.closeExpeditionLocked(seq, overlay.PanelDismissal{})
		return
	}
	showFor := expeditionShowFor
	if view.Message != "" {
		showFor = expeditionNoticeFor
	}
	e.timer = time.AfterFunc(showFor, func() {
		s.closeExpedition(seq, overlay.PanelDismissal{})
	})
	s.app.Event.Emit("expedition-view", view)
	s.boxes["labels"].show(client)
	if len(gems) > 0 {
		go s.priceExpeditionGems(seq, gems, view.priceLeague)
	}
}

// hideExpedition also cancels an OCR result that has not been shown yet.
func (s *AppService) hideExpedition() {
	s.closeExpedition(s.GetExpeditionView().Seq, overlay.PanelDismissal{})
}

func (s *AppService) closeExpedition(seq int, input overlay.PanelDismissal) {
	s.expedition.transition.Lock()
	defer s.expedition.transition.Unlock()
	s.closeExpeditionLocked(seq, input)
}

// A timer or input from an old view must never dismiss a later one.
func (s *AppService) closeExpeditionLocked(seq int, input overlay.PanelDismissal) {
	e := &s.expedition
	e.mu.Lock()
	if e.view.Seq != seq || (!e.up && !e.reading && e.stopInput == nil) {
		e.mu.Unlock()
		return
	}
	wasUp := e.up
	view, client, area := e.view, e.client, e.area
	var choice ExpeditionPrice
	picked := false
	if input.Left && wasUp && area.ID != "" {
		if i := pickExpeditionRow(view, client, input.X, input.Y); i >= 0 {
			choice, picked = view.Rows[i], true
		}
	}
	e.up, e.reading = false, false
	e.mu.Unlock()
	if e.stopInput != nil {
		e.stopInput()
		e.stopInput = nil
	}
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if s.app != nil {
		s.app.Event.Emit("expedition-clear", view.Seq)
	}
	if b := s.boxes["labels"]; b != nil && wasUp {
		b.Hide()
	}
	if picked {
		s.history.recordExpeditionChoice(s.history.league(), area, choice)
	}
}

// readExpedition reads the panel and prices its rewards; client is the
// game's client area on the screen (empty when the game is not found). gems
// are the uncut gem rows (row index to gem name) left to price once
// poe2scout's prices arrive.
func (s *AppService) readExpedition(seq int, hwnd uintptr) (view ExpeditionView, client image.Rectangle, gems map[int]string) {
	e := &s.expedition
	e.readMu.Lock()
	defer e.readMu.Unlock()
	catalog, err := s.overlayCatalog.Load(context.Background())
	if err != nil {
		log.Printf("expedition: catalog: %v", err)
		view.Message = "error"
		return view, client, nil
	}
	var names []string
	for _, group := range catalog.Items {
		if group.ID == "currency" {
			for _, entry := range group.Entries {
				names = append(names, entry.Type)
			}
		}
	}
	loc := s.screenLocale()
	if loc != nil {
		// Local names, and the English ones the game shows while Alt is held.
		names = append(loc.NamesFor(names), names...)
	}
	e.mu.Lock()
	current := e.reading && e.view.Seq == seq
	e.mu.Unlock()
	if !current || overlay.ForegroundWindow() != hwnd {
		return view, client, nil
	}
	panels, client, err := overlay.ReadGamePanels(hwnd, names)
	if err == nil && panels.IsWell {
		return s.wellView(panels.Well, loc), client, nil
	}
	rows := panels.Runes
	// Prices and recipes go by the English names; the label keeps the
	// name the game shows.
	display := make([]string, len(rows))
	if loc != nil {
		for i := range rows {
			if en, ok := loc.EnglishName(rows[i].Name); ok {
				display[i] = rows[i].Name
				rows[i].Name = en
			}
		}
	}
	if err != nil {
		log.Printf("expedition: screen text: %v", err)
		view.Message = "error"
		return view, client, nil
	}
	if len(rows) == 0 {
		view.Message = "notFound"
		return view, client, nil
	}
	areaLevel := 0
	if path, _ := s.gameLog.Load().(string); path != "" {
		areaLevel, _ = overlay.LastArea(path)
	}
	overlay.ResolveRuneCounts(rows, areaLevel)
	threshold := 0.0
	if last := s.eng.State().Last; last != nil {
		threshold = last.ThresholdEx
	}
	view.threshold = threshold
	snap := s.eng.Prices()
	view.DivineEx = overlay.QuoteCurrency(snap, "Divine Orb").DivineEx
	view.priceLeague = s.eng.Config().LeagueName
	if snap != nil && snap.League != "" {
		view.priceLeague = snap.League
	}
	view.League = s.eng.LeagueNote(view.priceLeague)
	style := s.expeditionStyler(snap)
	gems = map[int]string{}
	s.expedition.mu.Lock()
	gemPrices := s.expedition.gems
	if time.Since(s.expedition.gemsAt) > uncutGemsFor || s.expedition.gemsLeague != view.priceLeague {
		gemPrices = nil
	}
	s.expedition.mu.Unlock()
	var rights []float64
	for i, row := range rows {
		price := ExpeditionPrice{Name: row.Name, Display: display[i], Text: row.Text, Count: row.Count, CountKnown: row.CountRead,
			X: row.X, Y: row.Y, W: row.W, H: row.H}
		if row.Name != "" {
			if q := overlay.QuoteCurrency(snap, row.Name); q.Found {
				price.ValueEx = q.ValueEx
				if row.CountRead {
					price.ValueEx *= float64(row.Count)
				}
				price.Below = threshold > 0 && price.ValueEx < threshold
				style(&price)
			}
		} else if name, ok := overlay.UncutGem(row.Text); ok {
			price.Name = name
			// The shared price list carries skill and spirit gems by level
			// once the scan servers collect them; poe2scout fills in until
			// then, and for support gems.
			if q := overlay.QuoteCurrency(snap, name); q.Found {
				price.ValueEx = q.ValueEx * float64(max(1, row.Count))
				price.Below = threshold > 0 && price.ValueEx < threshold
				style(&price)
			} else if gemPrices != nil {
				price.ValueEx = gemPrices[name] * float64(max(1, row.Count))
				price.Below = price.ValueEx > 0 && threshold > 0 && price.ValueEx < threshold
				style(&price)
			} else {
				price.Pending = true
				gems[i] = name
			}
		}
		view.Rows = append(view.Rows, price)
		rights = append(rights, row.Right)
	}
	slices.Sort(rights)
	view.PanelRight = rights[len(rights)/2]
	return view, client, gems
}

// priceExpeditionGems fetches poe2scout's uncut gem prices in league, the
// league of the view's other prices, for the gem rows of read seq and puts
// them on their labels.
func (s *AppService) priceExpeditionGems(seq int, gems map[int]string, league string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	prices, err := collector.FetchScoutUncutGems(ctx, &http.Client{Timeout: 30 * time.Second}, league)
	if err != nil {
		log.Printf("expedition: uncut gem prices: %v", err)
	}
	style := s.expeditionStyler(s.eng.Prices())
	s.expedition.mu.Lock()
	if err == nil {
		s.expedition.gems, s.expedition.gemsAt, s.expedition.gemsLeague = prices, time.Now(), league
	}
	if s.expedition.view.Seq != seq {
		s.expedition.mu.Unlock()
		return
	}
	for i, name := range gems {
		if i >= len(s.expedition.view.Rows) {
			continue
		}
		row := &s.expedition.view.Rows[i]
		row.Pending = false
		row.ValueEx = prices[name] * float64(max(1, row.Count))
		row.Below = row.ValueEx > 0 && row.ValueEx < s.expedition.view.threshold
		style(row)
	}
	view := s.expedition.view
	view.Rows = slices.Clone(view.Rows)
	up := s.expedition.up
	s.expedition.mu.Unlock()
	if up {
		s.app.Event.Emit("expedition-view", view)
	}
}

// expeditionStyler colours a priced label as the loot filter would show an
// item of that worth.
func (s *AppService) expeditionStyler(snap *prices.Snapshot) func(*ExpeditionPrice) {
	cfg, ns := s.eng.Config(), s.eng.NeverSinkStyles()
	var rates prices.Rates
	if snap != nil {
		rates = snap.Rates
	}
	return func(p *ExpeditionPrice) {
		if t, ok := valueStyle(cfg, ns, rates, p.Name, p.ValueEx); ok {
			p.Bg, p.Color, p.Border = cssColor(t.BgColor), cssColor(t.TextColor), cssColor(t.Border)
		}
	}
}

// valueStyle is the look the loot filter gives an item worth valueEx: that
// of the highest value group whose threshold it reaches (the filter writes
// them highest first, and the first match wins). Divine Orb keeps its own
// group's look, as in the filter.
func valueStyle(cfg filter.Config, ns map[string]filter.Theme, rates prices.Rates, name string, valueEx float64) (filter.Theme, bool) {
	if name == "Divine Orb" {
		t, _ := cfg.Palette(filter.GroupDivine, ns)
		return t, true
	}
	if valueEx <= 0 {
		return filter.Theme{}, false
	}
	best, bestEx := -1, -1.0
	for i, g := range cfg.ItemGroups {
		if g.GroupMode() != filter.ItemGroupModeValue {
			continue
		}
		if ex := g.ThresholdEx(rates); ex > 0 && valueEx >= ex && ex > bestEx {
			best, bestEx = i, ex
		}
	}
	if best < 0 {
		return filter.Theme{}, false
	}
	t, _ := cfg.Palette(cfg.ItemGroups[best].StyleKey(), ns)
	return t, true
}

// cssColor turns a filter colour ("255 215 0 255") into CSS; "" when unset.
func cssColor(rgba string) string {
	f := strings.Fields(rgba)
	if len(f) < 3 {
		return ""
	}
	alpha := 1.0
	if len(f) > 3 {
		if a, err := strconv.Atoi(f[3]); err == nil {
			alpha = float64(a) / 255
		}
	}
	return fmt.Sprintf("rgba(%s,%s,%s,%.2f)", f[0], f[1], f[2], alpha)
}

func (s *AppService) subscribeExpedition(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.Enabled != next.Enabled || old.ExpeditionStripHidden != next.ExpeditionStripHidden || old.ExpeditionStripNames != next.ExpeditionStripNames {
			s.history.expeditionChanged()
		}
	})
}
