package app

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2filter/internal/engine"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
	"poe2filter/internal/tradehistory"
)

type recordingBox struct {
	handle                                    uintptr
	at                                        image.Rectangle
	shown, through, captureAffinity, excluded bool
	shows, hides, moves                       int
}

func (w *recordingBox) id() uintptr                        { return w.handle }
func (w *recordingBox) bounds() (image.Rectangle, bool)    { return w.at, !w.at.Empty() }
func (w *recordingBox) visible() bool                      { return w.shown }
func (w *recordingBox) display(at image.Rectangle, _ bool) { w.at, w.shown = at, true; w.shows++ }
func (w *recordingBox) hide()                              { w.shown = false; w.hides++ }
func (w *recordingBox) mouseThrough(on bool)               { w.through = on }
func (w *recordingBox) exclude(on bool) bool {
	w.excluded = on && w.captureAffinity
	return w.captureAffinity
}
func (w *recordingBox) moveDrag(at image.Rectangle) { w.at = at; w.moves++ }

var testClient = image.Rect(-1000, 100, 0, 900)

func testBoxes(names ...string) *AppService {
	s := &AppService{boxes: map[string]*gameBox{}}
	for _, name := range names {
		for _, d := range boxDefinitions() {
			if d.name == name {
				s.boxes[name] = &gameBox{def: d, window: &recordingBox{handle: uintptr(len(s.boxes) + 1), through: d.style == clickThrough}, client: func() (image.Rectangle, bool) { return testClient, true }}
			}
		}
	}
	return s
}

func TestBoxRegistry(t *testing.T) {
	seen := map[string]bool{}
	views := map[string]bool{}
	for _, d := range boxDefinitions() {
		if d.name == "" || seen[d.name] || d.view == "" || views[d.view] || d.position == nil || d.width <= 0 || d.height <= 0 {
			t.Fatalf("invalid Box %q, view %q", d.name, d.view)
		}
		seen[d.name], views[d.view] = true, true
		p := d.position(&overlay.Settings{})
		if d.grip && (p.Corner == nil || p.X == nil || p.Y == nil || d.style != clickThrough) {
			t.Errorf("incomplete draggable Box %s", d.name)
		}
	}
}

func TestBoxDragSavedPositionRoundTrip(t *testing.T) {
	for _, d := range boxDefinitions() {
		if !d.grip {
			continue
		}
		t.Run(d.name, func(t *testing.T) {
			s := testBoxes(d.name)
			s.overlaySettings = overlay.DefaultSettings()
			s.overlaySettings.Enabled = false
			s.overlaySettings.Normalize()
			s.eng = &engine.Engine{}
			s.history.store = tradehistory.New(t.TempDir())
			s.history.kakaoStore = s.history.store
			s.overlayClient = trade.NewInteractiveClient("Standard", 1)
			s.overlaySettingsPath = filepath.Join(t.TempDir(), "overlay.json")
			b := s.boxes[d.name]
			w := b.window.(*recordingBox)
			start := func(client image.Rectangle) image.Rectangle { return b.rect(client, &s.overlaySettings, 1, 100, 80) }
			if !b.beginPlacement(start) || !w.shown || w.through {
				t.Fatal("placement did not take the mouse")
			}
			s.placeBox(d.name, b, true, image.Rect(-2000, 1100, -1900, 1180))
			if want := image.Rect(-1000, 820, -900, 900); w.at != want {
				t.Fatalf("clamp got %v, want %v", w.at, want)
			}
			at := image.Rect(-750, 300, -650, 380)
			s.placeBox(d.name, b, true, at)
			if w.moves != 2 || !s.finishPlacement(d.name, true, true) || !w.through || w.shown {
				t.Fatal("placement did not finish")
			}
			// A later drag by the grip saves on button release without entering placement.
			b.show(at)
			at = at.Add(image.Pt(250, 200))
			s.placeBox(d.name, b, false, at)
			s.finishDrag(b, false)
			st := overlay.LoadSettings(s.overlaySettingsPath)
			if got := b.rect(testClient, &st, 1, 100, 80); got != at {
				t.Fatalf("reloaded %v, want %v", got, at)
			}
			raw, err := os.ReadFile(s.overlaySettingsPath)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			for _, suffix := range []string{"_corner", "_x", "_y"} {
				if fields[d.name+suffix] == nil {
					t.Errorf("missing legacy key %s%s", d.name, suffix)
				}
			}
		})
	}
}

func TestBoxFocusAndGrip(t *testing.T) {
	s := testBoxes("loot", "links")
	s.overlaySettings = overlay.DefaultSettings()
	s.overlaySettings.Enabled = true
	s.overlaySettings.InventoryScan = overlay.ScanOff
	b := s.boxes["loot"]
	w := b.window.(*recordingBox)
	g := &recordingBox{handle: 87}
	b.grip = &gameBox{window: g}
	s.followBoxFocus(true, 0)
	if w.shown {
		t.Fatal("disabled Box shown")
	}
	s.overlaySettings.InventoryScan = overlay.ScanManual
	s.followBoxFocus(true, 0)
	if !w.shown || !g.shown || g.at != gripRect("loot", testClient, w.at, 1) {
		t.Fatal("Box or grip misplaced")
	}
	s.followBoxFocus(false, g.id())
	if !w.shown {
		t.Fatal("grip focus hid Box")
	}
	s.followBoxFocus(false, s.boxes["links"].window.id())
	if w.shown || g.shown {
		t.Fatal("Box remained over focused links")
	}
}

func TestBoxesOutOfRead(t *testing.T) {
	s := testBoxes("stash", "sale-cell", "links", "expedition")
	at := image.Rect(20, 20, 80, 80)
	for _, b := range s.boxes {
		b.show(at)
	}
	stash := s.boxes["stash"]
	sw := stash.window.(*recordingBox)
	cell := s.boxes["sale-cell"]
	cw := cell.window.(*recordingBox)
	cw.captureAffinity = true
	links := s.boxes["links"]
	lw := links.window.(*recordingBox)
	links.show(at.Add(image.Pt(200, 0)))
	strip := s.boxes["expedition"]
	strip.Hide()
	g := &recordingBox{handle: 100}
	strip.grip = &gameBox{window: g}
	strip.grip.show(at)
	restore := s.boxesOutOfRead(at)
	if sw.shown || !cw.excluded || !cw.shown || !lw.shown || g.shown {
		t.Fatal("incorrect regional exclusion")
	}
	restoreAll := s.boxesOutOfRead(image.Rectangle{})
	if lw.shown {
		t.Fatal("whole-screen read missed links")
	}
	next := at.Add(image.Pt(2, 3))
	stash.show(next)
	strip.show(at)
	cell.Hide()
	if sw.shown || strip.window.visible() {
		t.Fatal("Box appeared during read")
	}
	restoreAll()
	restoreAll()
	if sw.shown || !lw.shown || g.shown {
		t.Fatal("nested read restored too early")
	}
	restore()
	if !sw.shown || sw.at != next || !strip.window.visible() || !g.shown || cw.shown || cw.excluded {
		t.Fatal("wrong final visibility, exclusion or position")
	}
}

func TestBoxFrontendRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../frontend/src/views.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range boxDefinitions() {
		if d.view == "sale-cell" {
			if _, err := os.Stat("../../frontend/public/sale-cell.html"); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if !strings.Contains(string(raw), "default as "+d.view+" }") {
			t.Errorf("no component mapping for %s", d.view)
		}
	}
}
