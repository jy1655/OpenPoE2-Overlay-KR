package app

import (
	"image"
	"log"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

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
func (s *AppService) GetLootStatus() LootStatusView {
	league := s.overlayClient.League()
	mode, _ := s.invScanMode()
	st := s.lootLog.State(league)
	s.overlayMu.RLock()
	hotkey := s.overlaySettings.InventoryScanHotkey
	fields := slices.Clone(s.overlaySettings.LootBoxFields)
	s.overlayMu.RUnlock()
	v := LootStatusView{Mode: mode, Hotkey: hotkey, Fields: fields, Placing: s.lootPlacing.Load(), Phase: LootUnknown, ExpLeft: s.lootLog.ExpLeft(league)}
	snap := s.eng.Prices()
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
func (s *AppService) SetLootBox(on bool) error {
	next := s.GetOverlaySettings()
	next.LootBoxHidden = !on
	_, err := s.SaveOverlaySettings(next)
	return err
}

func (s *AppService) lootBoxOn() bool {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	st := s.overlaySettings
	return st.Enabled && st.InventoryScan != overlay.ScanOff && !st.LootBoxHidden
}

func (s *AppService) emitLootStatus() {
	if s.app != nil {
		s.app.Event.Emit("loot-status", s.GetLootStatus())
	}
	s.syncLootBox()
}

// syncLootBox shows the loot box over the game while it is the active
// window and the box is on, and hides it otherwise.
func (s *AppService) syncLootBox() {
	defer s.syncGrip("loot")
	w := s.lootBoxWindow
	if w == nil || s.lootPlacing.Load() || s.boxMoving("loot") {
		return
	}
	if !s.lootBoxOn() || !s.boxesShown.Load() {
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	client, ok := overlay.GameClient()
	if !ok {
		return
	}
	showOver(w, s.lootBoxRect(client))
	giveFocusBack(w)
}

// lootBoxRect is the box's place in client for the current settings.
func (s *AppService) lootBoxRect(client image.Rectangle) image.Rectangle {
	s.overlayMu.RLock()
	st := s.overlaySettings
	s.overlayMu.RUnlock()
	dpi := 1.0
	if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
		dpi = float64(screen.ScaleFactor)
	}
	return boxRect(client, st.LootCorner, st.LootX, st.LootY, dpi, lootBoxWidth, lootBoxFrame+lootBoxLines(st.LootBoxFields)*lootBoxLine)
}

// PlaceLootBox starts placing the loot box over the game.
func (s *AppService) PlaceLootBox() string {
	w := s.lootBoxWindow
	if w == nil {
		return PlaceNoGame
	}
	client, ok := overlay.GameClient()
	if !ok {
		return PlaceNoGame
	}
	s.lootPlacing.Store(true)
	w.SetIgnoreMouseEvents(false)
	showOver(w, s.lootBoxRect(client))
	s.lootChanged()
	return PlaceOK
}

// FinishLootBoxPlace ends placing; with save, the box keeps the place it
// was dragged to, as a share of the game's client area.
func (s *AppService) FinishLootBoxPlace(save bool) {
	w := s.lootBoxWindow
	if w == nil || !s.lootPlacing.Load() {
		return
	}
	if save {
		r, okWin := overlay.WindowRect(uintptr(w.NativeWindow()))
		client, okGame := overlay.GameClient()
		if okWin && okGame && client.Dx() > 0 && client.Dy() > 0 {
			next := s.GetOverlaySettings()
			next.LootCorner = overlay.EarningsCustom
			next.LootX = float64(r.Min.X-client.Min.X) / float64(client.Dx())
			next.LootY = float64(r.Min.Y-client.Min.Y) / float64(client.Dy())
			if _, err := s.SaveOverlaySettings(next); err != nil {
				log.Printf("loot box: save place: %v", err)
			}
		}
	}
	w.SetIgnoreMouseEvents(true)
	s.lootPlacing.Store(false)
	w.Hide()
	s.lootChanged()
}

// boxWindows are the boxes that lie over the game.
func (s *AppService) boxWindows() []application.Window {
	var out []application.Window
	for _, w := range []application.Window{s.earningsWindow, s.expeditionStripWindow, s.lootBoxWindow, s.campaignBoxWindow, s.speedrunBoxWindow, s.sheets.window} {
		if w != nil {
			out = append(out, w)
		}
	}
	return out
}

// boxesOutOfRead keeps the boxes and their grips shown over screen area r
// (the whole screen when r is empty) out of a read of it, which would take
// them for part of the game, and returns what puts them back once the read
// is made. They stay on the screen: Windows leaves them out of the read.
// Leaving a window out applies to every capture of the screen at that
// moment, screen recorders included, so only windows over r are touched;
// the rest stay in recordings. Where Windows cannot (before Windows 10
// 2004) those over r are hidden for the read and shown again afterwards,
// as their settings say. Windows not showing are left alone.
func (s *AppService) boxesOutOfRead(r image.Rectangle) (back func()) {
	var out []uintptr
	hidden := false
	over := func(hwnd uintptr) bool {
		at, ok := overlay.WindowRect(hwnd)
		return r.Empty() || ok && at.Overlaps(r)
	}
	for _, w := range s.boxWindows() {
		if !w.IsVisible() {
			continue
		}
		hwnd := uintptr(w.NativeWindow())
		if !over(hwnd) {
			continue
		}
		if overlay.ExcludeFromCapture(hwnd, true) {
			out = append(out, hwnd)
		} else {
			w.Hide()
			hidden = true
		}
	}
	for _, box := range boxNames {
		g := s.grips[box]
		s.boxDrag.mu.Lock()
		on := s.boxDrag.gripOn[box]
		s.boxDrag.mu.Unlock()
		if g == nil || !on {
			continue
		}
		hwnd := uintptr(g.NativeWindow())
		if !over(hwnd) {
			continue
		}
		if overlay.ExcludeFromCapture(hwnd, true) {
			out = append(out, hwnd)
		} else {
			s.putGripAway(box)
			hidden = true
		}
	}
	return func() {
		for _, hwnd := range out {
			overlay.ExcludeFromCapture(hwnd, false)
		}
		if hidden {
			go s.syncBoxes()
		}
	}
}

// syncBoxes puts the boxes back as their settings say.
func (s *AppService) syncBoxes() {
	s.syncEarningsOverlay()
	s.syncExpeditionStrip()
	s.syncLootBox()
	s.syncCampaignBox()
	s.syncSpeedrunBox()
	s.syncCheatSheet()
}
