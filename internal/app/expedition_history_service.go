package app

import (
	"image"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"

	"poe2filter/internal/expeditionhistory"
	"poe2filter/internal/overlay"
)

type ExpeditionHistoryService struct {
	eventOutput
	boxPlacement
	priceData
	settings     settingsAccess
	store        *expeditionhistory.Store
	expedition   *expeditionState
	league       func() string
	sessionStart func() time.Time
}

// The Expedition history keeps the reward chosen on the Runeshape panel in
// each map. The game logs no choice, so it is taken from where the player
// clicks while the price labels show (the labels let clicks through to the
// game; the button is only seen, never pressed or held back). The map comes
// from the game's log: entering another map closes the choice of the one
// before, a trip to the hideout does not.

// ExpeditionEntry is one chosen reward as the tracker window shows it; Map
// is the map's name made readable from its id ("Wayward Isle").
type ExpeditionEntry struct {
	expeditionhistory.Entry
	Map string `json:"map"`
}

// ExpeditionHistoryView is what the tracker window and the overlay show.
// Pending is the latest reward chosen in the map the player is in and Map
// the sum of that map's choices. Session counts from the game's start
// (SessionStart, Unix ms), Today from local midnight, League all of it;
// every choice counts, the current map's included.
type ExpeditionHistoryView struct {
	League       string                  `json:"league"`
	Entries      []ExpeditionEntry       `json:"entries"`
	Pending      *ExpeditionEntry        `json:"pending"`
	Map          expeditionhistory.Total `json:"mapTotal"`
	SessionStart int64                   `json:"sessionStart"`
	Session      expeditionhistory.Total `json:"session"`
	Today        expeditionhistory.Total `json:"today"`
	LeagueTotal  expeditionhistory.Total `json:"leagueTotal"`
	DivineEx     float64                 `json:"divineEx"`
	// Strip shows the pending reward over the game; Placing is set while
	// the player drags its box to its place.
	Strip   bool `json:"strip"`
	Placing bool `json:"placing"`
	// Names lists the current map's choices in the box too.
	Names bool `json:"names"`
}

func (s *ExpeditionHistoryService) expeditionStripNames() bool {
	return s.settings.Get().ExpeditionStripNames
}

func (s *ExpeditionHistoryService) expeditionStripOn() bool {
	st := s.settings.Get()
	return st.Enabled && !st.ExpeditionStripHidden
}

// GetExpeditionHistory returns the current league's chosen rewards.
func (s *ExpeditionHistoryService) GetExpeditionHistory() ExpeditionHistoryView {
	league := s.league()
	entries := s.store.Entries(league)
	v := ExpeditionHistoryView{League: league, Strip: s.expeditionStripOn(), Placing: s.box("expedition").isPlacing(), Names: s.expeditionStripNames(), Entries: make([]ExpeditionEntry, len(entries))}
	for i, e := range entries {
		v.Entries[i] = ExpeditionEntry{Entry: e, Map: mapName(e.AreaID)}
	}
	if len(v.Entries) > 0 && !v.Entries[0].Done {
		p := v.Entries[0]
		v.Pending = &p
	}
	if snap := s.prices(); snap != nil {
		v.DivineEx = snap.Rates.DivineEx
	}
	start := s.sessionStart()
	now := time.Now()
	v.SessionStart = start.UnixMilli()
	v.Map = expeditionhistory.Open(entries)
	v.Session = expeditionhistory.Sum(entries, start)
	v.Today = expeditionhistory.Sum(entries, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	v.LeagueTotal = expeditionhistory.Sum(entries, time.Time{})
	return v
}

// UndoExpeditionChoice takes back the latest choice of the current map.
func (s *ExpeditionHistoryService) UndoExpeditionChoice() ExpeditionHistoryView {
	if _, ok, err := s.store.Undo(s.league()); err != nil {
		log.Printf("expedition history: undo: %v", err)
	} else if ok {
		s.expeditionChanged()
	}
	return s.GetExpeditionHistory()
}

// ResetExpeditionMap forgets every choice of the current map, for choosing
// again from the start.
func (s *ExpeditionHistoryService) ResetExpeditionMap() ExpeditionHistoryView {
	if n, err := s.store.ResetMap(s.league()); err != nil {
		log.Printf("expedition history: reset map: %v", err)
	} else if n > 0 {
		s.expeditionChanged()
	}
	return s.GetExpeditionHistory()
}

// DeleteExpeditionChoice forgets one choice, named by when it was made
// (RFC 3339 as the history shows it).
func (s *ExpeditionHistoryService) DeleteExpeditionChoice(at string) ExpeditionHistoryView {
	when, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return s.GetExpeditionHistory()
	}
	if ok, err := s.store.Delete(s.league(), when); err != nil {
		log.Printf("expedition history: delete: %v", err)
	} else if ok {
		s.expeditionChanged()
	}
	return s.GetExpeditionHistory()
}

// ClearExpeditionHistory forgets the chosen rewards of every league.
func (s *ExpeditionHistoryService) ClearExpeditionHistory() (ExpeditionHistoryView, error) {
	err := s.store.Clear()
	s.expeditionChanged()
	return s.GetExpeditionHistory(), err
}

// SetExpeditionStrip shows or hides the chosen reward over the game.
func (s *ExpeditionHistoryService) SetExpeditionStrip(on bool) (ExpeditionHistoryView, error) {
	_, err := s.settings.Update(func(next *overlay.Settings) { next.ExpeditionStripHidden = !on })
	return s.GetExpeditionHistory(), err
}

func (s *ExpeditionHistoryService) expeditionChanged() {
	if s.eventsAvailable() {
		s.emit("expedition-history", s.GetExpeditionHistory())
	}
	s.syncExpeditionStrip()
}

// The Expedition box's size in window pixels: the current map's and this
// session's chosen rewards, one line each; with the names on, wider and a
// line more for each of the map's choices, up to expeditionStripNameRows.
const (
	expeditionStripWidth     = 190
	expeditionStripHeight    = 46
	expeditionStripNameWidth = 290
	expeditionStripRowHeight = 17
	expeditionStripNameRows  = 8
)

// expeditionStripMaxHeight is the box's height with the most names: the
// window is made that big, as a see-through window takes the mouse only
// over the size it was made with.
var expeditionStripMaxHeight = func() int { _, h := expeditionStripSize(expeditionStripNameRows + 1); return h }()

// expeditionStripSize is the box's size for names of the map's choices
// (0: names off or none chosen yet); past the row limit one line says how
// many more there are.
func expeditionStripSize(names int) (w, h int) {
	if names <= 0 {
		return expeditionStripWidth, expeditionStripHeight
	}
	rows := min(names, expeditionStripNameRows+1)
	return expeditionStripNameWidth, expeditionStripHeight + 4 + rows*expeditionStripRowHeight
}

// syncExpeditionStrip shows the totals of the chosen rewards over the game
// while it is the active window, the box is switched on and the league has a
// choice, and hides it otherwise.
func (s *ExpeditionHistoryService) syncExpeditionStrip() {
	s.syncBox("expedition", func() bool {
		return s.expeditionStripOn() && len(s.store.Entries(s.league())) > 0
	}, s.expeditionStripRect)
}

// expeditionStripRect is the box's place in client for the current settings.
func (s *ExpeditionHistoryService) expeditionStripRect(client image.Rectangle) image.Rectangle {
	st := s.settings.Get()
	dpi := s.boxDPI()
	names := 0
	if st.ExpeditionStripNames && !s.box("expedition").isPlacing() {
		names = expeditionhistory.Open(s.store.Entries(s.league())).Maps
	}
	w, h := expeditionStripSize(names)
	return s.box("expedition").rect(client, &st, dpi, w, h)
}

// PlaceExpeditionStrip starts placing the Expedition box over the game.
func (s *ExpeditionHistoryService) PlaceExpeditionStrip() string {
	if !s.box("expedition").beginPlacement(s.expeditionStripRect) {
		return PlaceNoGame
	}
	s.expeditionChanged()
	return PlaceOK
}

// FinishExpeditionPlace ends placing; with save, the box keeps the place it
// was dragged to, as a share of the game's client area.
func (s *ExpeditionHistoryService) FinishExpeditionPlace(save bool) {
	if !s.finishPlacement("expedition", save, true) {
		return
	}
	s.expeditionChanged()
}

// expeditionClicked takes a left click at screen pixel x, y while the labels
// of read seq showed: on a reward's row, that reward is chosen.
func (s *ExpeditionHistoryService) expeditionClicked(seq, x, y int) {
	s.expedition.mu.Lock()
	view, client, area := s.expedition.view, s.expedition.client, s.expedition.area
	s.expedition.mu.Unlock()
	if view.Seq != seq || area.ID == "" {
		return
	}
	i := pickExpeditionRow(view, client, x, y)
	if i < 0 {
		return
	}
	row := view.Rows[i]
	e := expeditionhistory.Entry{
		At: time.Now(), AreaID: area.ID, AreaLevel: area.Level, Seed: area.Seed,
		Name: row.Name, Display: row.Display, Text: row.Text, Count: row.Count, CountKnown: row.CountKnown, ValueEx: row.ValueEx,
	}
	if err := s.store.Choose(s.league(), e); err != nil {
		log.Printf("expedition history: %v", err)
	}
	s.expeditionChanged()
}

// expeditionAreaEntered follows the game into an area: another map closes
// the pending choice.
func (s *ExpeditionHistoryService) expeditionAreaEntered(a overlay.Area) {
	changed, err := s.store.Entered(s.league(), a.ID, a.Seed, a.Rest())
	if err != nil {
		log.Printf("expedition history: %v", err)
	}
	if changed {
		s.expeditionChanged()
	}
}

// pickExpeditionRow returns the row a click at screen pixel x, y fell on,
// or -1. Rows are bands of the panel's height split halfway between their
// lines; across, the click must be left of the panel's right edge and not
// far left of the reward texts (the rune icons sit there).
func pickExpeditionRow(view ExpeditionView, client image.Rectangle, x, y int) int {
	if len(view.Rows) == 0 || client.Empty() {
		return -1
	}
	cx, cy := float64(x-client.Min.X), float64(y-client.Min.Y)
	type band struct {
		i      int
		center float64
	}
	bands := make([]band, len(view.Rows))
	left, height := view.Rows[0].X, 0.0
	for i, r := range view.Rows {
		bands[i] = band{i, r.Y + r.H/2}
		left = min(left, r.X)
		height += r.H
	}
	height /= float64(len(view.Rows))
	if cx > view.PanelRight+height || cx < left-12*height {
		return -1
	}
	slices.SortFunc(bands, func(a, b band) int {
		switch {
		case a.center < b.center:
			return -1
		case a.center > b.center:
			return 1
		}
		return 0
	})
	// A lone row reaches a line height above and below its text.
	gap := 2 * height
	if len(bands) > 1 {
		gap = (bands[len(bands)-1].center - bands[0].center) / float64(len(bands)-1)
	}
	for k, b := range bands {
		top, bottom := b.center-gap/2, b.center+gap/2
		if k > 0 {
			top = (bands[k-1].center + b.center) / 2
		}
		if k < len(bands)-1 {
			bottom = (b.center + bands[k+1].center) / 2
		}
		if cy >= top && cy < bottom {
			return b.i
		}
	}
	return -1
}

// mapName makes an area id readable: "MapWaywardIsle" → "Wayward Isle".
func mapName(id string) string {
	id = strings.TrimPrefix(id, "Map")
	var b strings.Builder
	prev := rune(0)
	for _, r := range id {
		if r == '_' {
			r = ' '
		} else if unicode.IsUpper(r) && prev != 0 && prev != ' ' && !unicode.IsUpper(prev) {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	return strings.TrimSpace(b.String())
}

func (s *AppService) syncExpeditionStrip() { s.history.syncExpeditionStrip() }
