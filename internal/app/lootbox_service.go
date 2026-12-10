package app

import (
	"image"
	"slices"
	"time"

	"poe2filter/internal/lootlog"
	"poe2filter/internal/overlay"
)

// The loot box lies over the game while the inventory scan is on, in maps
// too: what the next map starts from (the last read in the hideout and when
// it was made), the map the player is in and the read it began from, the
// reads back from it, what the last map brought and the open session's
// figures (see lootlog.Session).

// Where the loot log stands, as the box words it.
const (
	LootUnknown = "unknown" // the game's log has not said where the player is
	LootNoBase  = "noBase"  // in a hideout, no read yet
	LootBased   = "based"   // in a hideout, the next map's base read
	LootInMap   = "inMap"
	LootBack    = "back"    // home from a map, its inventory not read yet
	LootReading = "reading" // reading what the map brought (automatic scan)
)

// LootStatusView is what the loot box shows. InvEx is the worth of the
// inventory last read in a hideout or town (in a map: the read the map
// began from, at BaseAt, Unix ms; 0 when none); Fresh tells it was read on
// this visit to the hideout. Map names the map the player is in or came
// back from (Entered: when they went in). ReadingUntil (Unix ms) is when
// the reads back from the map stop counting; Hotkey is the scan's shortcut
// (the manual rule reads only with it). LastRun is the latest map
// run filed, at LastRunAt. Session, SessionStart (Unix ms), CostEx and
// Farm are the open session's (zero when none is open).
type LootStatusView struct {
	Mode         string        `json:"mode"`
	Hotkey       string        `json:"hotkey"`
	Placing      bool          `json:"placing"`
	Phase        string        `json:"phase"`
	InvEx        float64       `json:"invEx"`
	BaseAt       int64         `json:"baseAt"`
	Fresh        bool          `json:"fresh"`
	Unsure       int           `json:"unsure"`
	Map          string        `json:"map"`
	Entered      int64         `json:"entered"`
	ReadingUntil int64         `json:"readingUntil"`
	LastRun      *InvScanMap   `json:"lastRun"`
	LastRunAt    int64         `json:"lastRunAt"`
	Session      lootlog.Total `json:"session"`
	SessionStart int64         `json:"sessionStart"`
	CostEx       float64       `json:"costEx"`
	Farm         FarmView      `json:"farm"`
	Fields       []string      `json:"fields"`
	DivineEx     float64       `json:"divineEx"`
	// ExpLeft is the experience the next level still takes (nil: not known).
	ExpLeft *int64 `json:"expLeft"`
}

// The loot box's size in window pixels: its width, and per line shown
// (lootBoxLines) besides the frame. The window is made as tall as every
// line needs (lootBoxMaxHeight): a see-through window takes the mouse only
// over the size it was made with, not one SetWindowPos gives it later.
const (
	lootBoxWidth = 250
	lootBoxLine  = 17
	lootBoxFrame = 12
)

var lootBoxMaxHeight = lootBoxFrame + len(overlay.LootBoxFieldKeys)*lootBoxLine

func lootBoxLines(fields []string) int { return max(1, len(fields)) }

// GetLootStatus returns what the loot box shows.
func (s *LootService) GetLootStatus() LootStatusView {
	league := s.league()
	mode, _ := s.invScanMode()
	st := s.lootLog.State(league)
	settings := s.settings.Get()
	hotkey, fields := settings.InventoryScanHotkey, settings.LootBoxFields
	v := LootStatusView{Mode: mode, Hotkey: hotkey, Fields: fields, Placing: s.box("loot").isPlacing(), Phase: LootUnknown, ExpLeft: s.lootLog.ExpLeft(league)}
	snap := s.prices()
	worth := func(sc *lootlog.Scan) float64 {
		var sum float64
		for name, n := range sc.Items {
			sum += overlay.QuoteCurrency(snap, name).ValueEx * float64(n)
		}
		return sum
	}
	if snap != nil {
		v.DivineEx = overlay.QuoteCurrency(snap, "Divine Orb").DivineEx
	}
	base, fresh := st.Last, st.Fresh
	switch {
	case !st.Known:
	case st.InRest && st.Back:
		v.Phase, v.Map = LootBack, mapName(st.TripArea)
		if until := s.autoScan.readingUntil.Load(); until > time.Now().UnixMilli() {
			v.Phase, v.ReadingUntil = LootReading, until
		}
	case st.InRest && st.Last == nil:
		v.Phase = LootNoBase
	case st.InRest:
		v.Phase = LootBased
	default:
		v.Phase = LootInMap
		base, fresh = nil, false
		if st.TripArea != "" && !st.Back {
			v.Map, v.Entered = mapName(st.TripArea), st.Entered.UnixMilli()
			base, fresh = st.Base, st.TripFresh
		}
	}
	if base != nil {
		v.InvEx, v.BaseAt, v.Fresh, v.Unsure = worth(base), base.At.UnixMilli(), fresh, base.Unsure
	}
	sessions, by, _, list := s.lootSessions(league)
	if n := len(sessions); n > 0 && sessions[n-1].Open() {
		now, running := s.farmNow()
		sv := s.sessionView(league, n, sessions[n-1], by[n-1], now, running)
		v.Farm, v.Session, v.SessionStart, v.CostEx = sv.Farm, sv.Total, sv.Start, sv.CostEx
	}
	if len(list) > 0 && len(list[0].Runs) > 0 {
		m := list[0]
		r := m.Runs[len(m.Runs)-1]
		v.LastRun = &InvScanMap{Name: mapName(m.AreaID), RunEx: r.ValueEx, MapEx: m.ValueEx, Runs: len(m.Runs), Fresh: r.Fresh, NoBase: r.NoBase || r.Unread, Unsure: r.Unsure, Exp: r.Exp, Gold: r.Gold}
		v.LastRunAt = r.To.UnixMilli()
	}
	return v
}

// SetLootBox shows or hides the loot box over the game.
func (s *LootService) SetLootBox(on bool) error {
	_, err := s.settings.Update(func(next *overlay.Settings) { next.LootBoxHidden = !on })
	return err
}

func (s *LootService) lootBoxOn() bool {
	st := s.settings.Get()
	return st.Enabled && st.InventoryScan != overlay.ScanOff && !st.LootBoxHidden
}

func (s *LootService) emitLootStatus() {
	if s.eventsAvailable() {
		s.emit("loot-status", s.GetLootStatus())
	}
	s.syncLootBox()
}

// syncLootBox shows the loot box over the game while it is the active
// window and the box is on, and hides it otherwise.
func (s *LootService) syncLootBox() {
	s.syncBox("loot", s.lootBoxOn, s.lootBoxRect)
}

// lootBoxRect is the box's place in client for the current settings.
func (s *LootService) lootBoxRect(client image.Rectangle) image.Rectangle {
	st := s.settings.Get()
	dpi := s.boxDPI()
	return s.box("loot").rect(client, &st, dpi, lootBoxWidth, lootBoxFrame+lootBoxLines(st.LootBoxFields)*lootBoxLine)
}

// PlaceLootBox starts placing the loot box over the game.
func (s *LootService) PlaceLootBox() string {
	if !s.box("loot").beginPlacement(s.lootBoxRect) {
		return PlaceNoGame
	}
	s.lootChanged()
	return PlaceOK
}

// FinishLootBoxPlace ends placing; with save, the box keeps the place it
// was dragged to, as a share of the game's client area.
func (s *LootService) FinishLootBoxPlace(save bool) {
	if !s.finishPlacement("loot", save, true) {
		return
	}
	s.lootChanged()
}

func (s *LootService) subscribeLoot(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.Enabled != next.Enabled || old.InventoryScan != next.InventoryScan || old.LootBoxHidden != next.LootBoxHidden || !slices.Equal(old.LootBoxFields, next.LootBoxFields) {
			s.lootChanged()
		}
	})
}

func (s *AppService) syncLootBox() { s.loot.syncLootBox() }
