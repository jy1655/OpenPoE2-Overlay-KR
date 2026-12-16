package app

import (
	"image"
	"sync"
	"time"

	"poe2filter/internal/overlay"
)

// Draggable Boxes let clicks through to the game, except for each one's grip: a small window just outside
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
	// heights are what the boxes' pages last said they need (FitBox).
	heights map[string]int
}

// The campaign and speedrun boxes are as tall as what they say. Before
// their page has told its height it is boxStartHeight; placing a box without
// anything to say needs room for its buttons.
const (
	boxStartHeight = 110
	boxPlaceHeight = 64
)

// FitBox sizes box's window to its page's height (window pixels). A window
// taller than the box it draws would stop it short of the game's lower edge.
func (s *AppService) FitBox(box string, height int) {
	if box != "campaign" && box != "speedrun" || height <= 0 {
		return
	}
	st := &s.boxDrag
	st.mu.Lock()
	changed := st.heights[box] != height
	if changed {
		if st.heights == nil {
			st.heights = map[string]int{}
		}
		st.heights[box] = height
	}
	st.mu.Unlock()
	if !changed {
		return
	}
	if box == "campaign" {
		s.campaignGuide.syncCampaignBox()
	} else {
		s.speedrun.syncSpeedrunBox()
	}
}

// boxHeight is the window height of a box sized by FitBox, at most limit.
func (s *AppService) boxHeight(box string, limit int) int {
	s.boxDrag.mu.Lock()
	height := s.boxDrag.heights[box]
	s.boxDrag.mu.Unlock()
	if height == 0 {
		height = boxStartHeight
	}
	if s.box(box).isPlacing() {
		height = max(height, boxPlaceHeight)
	}
	return min(height, limit)
}

// A grip is shown by Wails only once: its showing activates the window,
// and the grip, unlike the boxes, takes the mouse, so the game would lose
// the keys (and the scan, that reads only while the game is in front).
// After that it is laid over the game without being activated, and put
// away off the screen rather than hidden: a hidden WebView can leave its
// place taking clicks.
var gripAway = image.Rect(-32000, -32000, -32000+gripWidth, -32000+gripHeight)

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
	w := s.boxes[box]
	placing := w.isPlacing()
	if w == nil || !w.def.grip || !placing && !w.IsVisible() {
		return
	}

	start, okWin := w.bounds()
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
func (s *AppService) followPointer(box string, w *gameBox, placing bool, start image.Rectangle, from image.Point) {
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
	s.finishDrag(w, placing)
}

func (s *AppService) finishDrag(w *gameBox, placing bool) {
	s.boxDrag.mu.Lock()
	s.boxDrag.box = ""
	s.boxDrag.mu.Unlock()
	if !placing {
		s.keepBoxPlace(w)
		s.syncBoxes(afterDrag)
	}
}

// placeBox lays box at r, kept inside the game's client area, and its grip
// by it. A box hidden meanwhile (to read the screen under it) stays hidden
// until the drag ends.
func (s *AppService) placeBox(box string, w *gameBox, placing bool, r image.Rectangle) {
	if !placing && !w.IsVisible() {
		return
	}
	client, ok := w.client()
	if ok {
		r = r.Add(image.Pt(max(0, client.Min.X-r.Min.X), max(0, client.Min.Y-r.Min.Y)))
		r = r.Sub(image.Pt(max(0, r.Max.X-client.Max.X), max(0, r.Max.Y-client.Max.Y)))
	}
	w.dragTo(r)
	if !placing && ok {
		s.placeGrip(box, client, r)
	}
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
	b := s.boxes[box]
	if b == nil {
		return
	}
	g := b.grip
	if g == nil {
		return
	}
	dpi := s.boxDPI()
	g.show(gripRect(box, client, r, dpi))
}

// syncGrip shows box's grip by the box while the box shows over the game
// (not while it is being placed: the box takes the mouse then), and hides
// it otherwise.
func (s *AppService) syncGrip(box string) {
	b := s.boxes[box]
	if b == nil {
		return
	}
	g := b.grip
	if g == nil {
		return
	}
	if !b.isPlacing() && b.IsVisible() {
		if r, ok := b.bounds(); ok {
			if client, ok := b.client(); ok {
				s.placeGrip(box, client, r)
				return
			}
		}
	}
	if g.IsVisible() {
		g.Hide()
	}
}
