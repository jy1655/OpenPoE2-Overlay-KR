package app

import (
	"image"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/overlay"
)

// The boxes over the game ("loot", "expedition", "earnings", "campaign",
// "speedrun", "sheet") let clicks
// through to it, except for each one's grip: a small window just outside
// its top-right corner. Dragging the grip moves the box, and letting go
// keeps the box there. While a box is being placed from the tracker window
// the box itself takes the mouse and is dragged the same way.
//
// Dragging is done by the app, neither by Windows' move loop nor by the
// pages: the boxes never take the focus, so the game stays in front, and a
// window not in front gets the mouse only while the pointer is over it,
// even one that captured it. A grip is small: the pointer left it as soon
// as it moved faster than the grip followed, and the button was let go over
// the game, so the page never saw the drag end. The page only says that a
// drag begins (DragBox); the app then follows the pointer and the buttons
// itself until the button is let go.

var boxNames = []string{"loot", "expedition", "earnings", "campaign", "speedrun", "sheet"}

// The grip's size and its gap to the box, in window pixels.
const (
	gripWidth  = 14
	gripHeight = 11
	gripGap    = 2
)

// boxDragPace is how often a drag looks at the pointer.
const boxDragPace = 10 * time.Millisecond

type boxDragState struct {
	mu  sync.Mutex // guards the state below
	box string     // the box being dragged ("" when none)
	// grips that Wails has shown once (later shown and put away without
	// it), and those showing now.
	gripReady map[string]bool
	gripOn    map[string]bool
}

// A grip is shown by Wails only once: its showing activates the window,
// and the grip, unlike the boxes, takes the mouse, so the game would lose
// the keys (and the scan, that reads only while the game is in front).
// After that it is laid over the game without being activated, and put
// away off the screen rather than hidden: a hidden WebView can leave its
// place taking clicks.
var gripAway = image.Rect(-32000, -32000, -32000+gripWidth, -32000+gripHeight)

// boxWindow is the window of box, and whether it is being placed.
func (s *AppService) boxWindow(box string) (application.Window, bool) {
	switch box {
	case "loot":
		return s.lootBoxWindow, s.lootPlacing.Load()
	case "expedition":
		return s.expeditionStripWindow, s.expeditionPlacing.Load()
	case "earnings":
		return s.earningsWindow, s.earningsPlacing.Load()
	case "campaign":
		return s.campaignBoxWindow, s.campaignPlacing.Load()
	case "speedrun":
		return s.speedrunBoxWindow, s.speedrunPlacing.Load()
	case "sheet":
		return s.sheets.window, false
	}
	return nil, false
}

// boxMoving tells whether box is being dragged: its place then is the
// drag's, not the settings'.
func (s *AppService) boxMoving(box string) bool {
	s.boxDrag.mu.Lock()
	defer s.boxDrag.mu.Unlock()
	return s.boxDrag.box == box
}

// DragBox moves box with the pointer, kept inside the game's client area,
// until the mouse button is let go: while it is being placed, or by its
// grip while it shows. Let go of by its grip, the box keeps its new place.
// A drag asked for while another one runs does nothing.
func (s *AppService) DragBox(box string) {
	w, placing := s.boxWindow(box)
	if w == nil || !placing && !w.IsVisible() {
		return
	}
	hwnd := uintptr(w.NativeWindow())
	start, okWin := overlay.WindowRect(hwnd)
	x, y, okCur := overlay.CursorPosition()
	if !okWin || !okCur {
		return
	}
	st := &s.boxDrag
	st.mu.Lock()
	if st.box != "" {
		st.mu.Unlock()
		return
	}
	st.box = box
	st.mu.Unlock()
	go s.followPointer(box, w, placing, start, image.Pt(x, y))
}

// followPointer moves box (window w, at start when the pointer was at from)
// by as far as the pointer goes until no mouse button is down, then ends
// the drag.
func (s *AppService) followPointer(box string, w application.Window, placing bool, start image.Rectangle, from image.Point) {
	hwnd := uintptr(w.NativeWindow())
	last := from
	for {
		down := overlay.MouseButtonDown()
		if x, y, ok := overlay.CursorPosition(); ok && (x != last.X || y != last.Y) {
			last = image.Pt(x, y)
			s.placeBox(box, w, placing, start.Add(last.Sub(from)))
		}
		if !down {
			break
		}
		time.Sleep(boxDragPace)
	}
	s.boxDrag.mu.Lock()
	s.boxDrag.box = ""
	s.boxDrag.mu.Unlock()
	if !placing {
		s.keepBoxPlace(box, hwnd)
	}
}

// placeBox lays box at r, kept inside the game's client area, and its grip
// by it. A box hidden meanwhile (to read the screen under it) stays hidden
// until the drag ends.
func (s *AppService) placeBox(box string, w application.Window, placing bool, r image.Rectangle) {
	if !placing && !w.IsVisible() {
		return
	}
	client, ok := overlay.GameClient()
	if ok {
		r = r.Add(image.Pt(max(0, client.Min.X-r.Min.X), max(0, client.Min.Y-r.Min.Y)))
		r = r.Sub(image.Pt(max(0, r.Max.X-client.Max.X), max(0, r.Max.Y-client.Max.Y)))
	}
	overlay.ShowOver(uintptr(w.NativeWindow()), r)
	if !placing && ok {
		s.placeGrip(box, client, r)
	}
}

// keepBoxPlace keeps box's place (window hwnd) as a share of the game's
// client area, and puts the boxes back as the settings now say.
func (s *AppService) keepBoxPlace(box string, hwnd uintptr) {
	r, okWin := overlay.WindowRect(hwnd)
	client, okGame := overlay.GameClient()
	if !okWin || !okGame || client.Dx() <= 0 || client.Dy() <= 0 {
		return
	}
	fx := float64(r.Min.X-client.Min.X) / float64(client.Dx())
	fy := float64(r.Min.Y-client.Min.Y) / float64(client.Dy())
	next := s.GetOverlaySettings()
	switch box {
	case "loot":
		next.LootCorner, next.LootX, next.LootY = overlay.EarningsCustom, fx, fy
	case "expedition":
		next.ExpeditionCorner, next.ExpeditionX, next.ExpeditionY = overlay.EarningsCustom, fx, fy
	case "earnings":
		next.EarningsCorner, next.EarningsX, next.EarningsY = overlay.EarningsCustom, fx, fy
	case "campaign":
		next.CampaignCorner, next.CampaignX, next.CampaignY = overlay.EarningsCustom, fx, fy
	case "speedrun":
		next.SpeedrunCorner, next.SpeedrunX, next.SpeedrunY = overlay.EarningsCustom, fx, fy
	case "sheet":
		next.SheetCorner, next.SheetX, next.SheetY = overlay.EarningsCustom, fx, fy
	}
	if _, err := s.SaveOverlaySettings(next); err != nil {
		log.Printf("%s box: save place: %v", box, err)
	}
	s.syncBoxes()
}

// gripRect is where box's grip goes for the box at r: just above its
// top-right corner, or, with no room above, right of it (left of the box
// when that is off the game too).
func gripRect(box string, client, r image.Rectangle, dpi float64) image.Rectangle {
	w, h, gap := int(gripWidth*dpi), int(gripHeight*dpi), int(gripGap*dpi)
	if box == "campaign" {
		// Room for its buttons: the layout pictures (◀ 지형 ▶) and the AI question.
		w, h = int(campaignGripWidth*dpi), int(20*dpi)
	}
	g := image.Rect(r.Max.X-w, r.Min.Y-gap-h, r.Max.X, r.Min.Y-gap)
	if g.Min.Y >= client.Min.Y {
		return g
	}
	g = image.Rect(r.Max.X+gap, r.Min.Y, r.Max.X+gap+w, r.Min.Y+h)
	if g.Max.X <= client.Max.X {
		return g
	}
	return image.Rect(r.Min.X-gap-w, r.Min.Y, r.Min.X-gap, r.Min.Y+h)
}

// placeGrip shows box's grip by the box at r.
func (s *AppService) placeGrip(box string, client, r image.Rectangle) {
	g := s.grips[box]
	if g == nil {
		return
	}
	dpi := 1.0
	if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
		dpi = float64(screen.ScaleFactor)
	}
	hwnd := uintptr(g.NativeWindow())
	st := &s.boxDrag
	st.mu.Lock()
	if st.gripReady == nil {
		st.gripReady, st.gripOn = map[string]bool{}, map[string]bool{}
	}
	first, wasOn := !st.gripReady[box], st.gripOn[box]
	st.gripReady[box], st.gripOn[box] = true, true
	st.mu.Unlock()
	at := gripRect(box, client, r, dpi)
	if wasOn {
		// Only moved: raised again it would cover a price check opened over
		// it, and take its clicks.
		overlay.MoveTo(hwnd, at)
		return
	}
	if first {
		// In place before Wails shows it, not in the middle of the screen.
		overlay.Popup(hwnd)
		overlay.MoveTo(hwnd, at)
		g.Show()
	}
	// Again after Wails' first showing, which may set the frame back.
	overlay.Popup(hwnd)
	overlay.ShowOver(hwnd, at)
	if overlay.ForegroundWindow() == hwnd {
		overlay.FocusGame()
	}
}

// putGripAway takes box's grip off the screen.
func (s *AppService) putGripAway(box string) {
	g := s.grips[box]
	st := &s.boxDrag
	st.mu.Lock()
	on := st.gripOn[box]
	if on {
		st.gripOn[box] = false
	}
	st.mu.Unlock()
	if g != nil && on {
		overlay.ShowOver(uintptr(g.NativeWindow()), gripAway)
	}
}

// syncGrip shows box's grip by the box while the box shows over the game
// (not while it is being placed: the box takes the mouse then), and hides
// it otherwise.
func (s *AppService) syncGrip(box string) {
	g := s.grips[box]
	if g == nil {
		return
	}
	w, placing := s.boxWindow(box)
	if w != nil && !placing && w.IsVisible() {
		if r, ok := overlay.WindowRect(uintptr(w.NativeWindow())); ok {
			if client, ok := overlay.GameClient(); ok {
				s.placeGrip(box, client, r)
				return
			}
		}
	}
	s.putGripAway(box)
}
