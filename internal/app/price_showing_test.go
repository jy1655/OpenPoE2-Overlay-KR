package app

import (
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/engine"
	"poe2filter/internal/overlay"
)

func priceWindow(t *testing.T) *AppService {
	return &AppService{eng: engine.New(engine.Options{Dir: t.TempDir()}), settings: settingsStore{value: overlay.DefaultSettings()}}
}

// Whatever a capture waited for (the trade lists, an alert's sound, the window
// itself), what was asked for after it stays.
func TestALateCaptureLeavesWhatWasAskedForSince(t *testing.T) {
	s := priceWindow(t)
	asked := s.captures.Add(1)
	s.showing.Lock() // another showing is under way
	done := make(chan struct{})
	go func() {
		s.showAsked(asked, false, overlay.Snapshot{Error: "the item before"})
		close(done)
	}()
	time.Sleep(20 * time.Millisecond) // it waits by now
	s.captures.Add(1)
	s.setOverlaySnapshot(overlay.Snapshot{Mode: "ai"})
	s.asking = true
	s.showing.Unlock()
	<-done
	if got := s.GetOverlaySnapshot(); got.Mode != "ai" || got.Error != "" || !s.asking {
		t.Errorf("the question gave way to %+v", got)
	}

	s.showAsked(s.captures.Add(1), false, overlay.Snapshot{Error: "newest"})
	if got := s.GetOverlaySnapshot(); got.Error != "newest" {
		t.Errorf("shown %+v", got)
	}
}

// The other way round: a question asked before a capture does not take that
// item's window over.
func TestALateQuestionLeavesTheNewerItem(t *testing.T) {
	s := priceWindow(t)
	w := &shownWindow{}
	s.overlayWindow = w
	asked := s.captures.Add(1)
	s.captures.Add(1)
	if !s.askInOverlay(asked) || s.asking || w.focused {
		t.Errorf("asking %t, focused %t", s.asking, w.focused)
	}
}

// shownWindow is a visible price window; only what the tests reach is there.
type shownWindow struct {
	application.Window
	focused, hidden bool
}

func (w *shownWindow) IsVisible() bool { return !w.hidden }
func (w *shownWindow) Hide() application.Window {
	w.hidden = true
	return w
}
func (w *shownWindow) Focus()                        { w.focused = true }
func (w *shownWindow) EmitEvent(string, ...any) bool { return false }
func (w *shownWindow) NativeWindow() unsafe.Pointer  { return nil }

func TestACaptureIsDroppedOnceThePlayerIsElsewhere(t *testing.T) {
	s := priceWindow(t)
	asked := s.captures.Add(1)
	for _, tc := range []struct {
		closeMode, mode string
		elsewhere, late bool
	}{
		{overlay.CloseOnClick, "", false, false},
		{overlay.CloseOnClick, "", true, true}, // the window would take the focus there
		{overlay.CloseOnMovement, "", true, true},
		{overlay.CloseManually, "", true, false},    // takes none, and stays open there
		{overlay.CloseManually, "hide", true, true}, // is typed in, whatever prices do
	} {
		s.settings.value.CloseMode = tc.closeMode
		if got := s.comesTooLate(asked, tc.mode, tc.elsewhere); got != tc.late {
			t.Errorf("%+v: too late %t", tc, got)
		}
	}
	s.captures.Add(1)
	if !s.comesTooLate(asked, "", false) {
		t.Error("superseded, and still shown")
	}
}

// A window shown beside the game's focus never had it. An event that it lost
// the focus was the window's before, for another item.
func TestALateBlurLeavesTheNextPriceOpen(t *testing.T) {
	blurred := func(shown, watched int64, focused func(*AppService) bool) bool {
		s := priceWindow(t)
		s.settings.value.CloseMode = overlay.CloseOnClick
		w := &shownWindow{}
		s.overlayWindow = w
		s.quiet.shown.Store(shown)
		s.quiet.watched.Store(watched)
		s.priceBlurred(func() bool { return focused(s) })
		return w.hidden
	}
	no := func(*AppService) bool { return false }
	if !blurred(4, 0, no) {
		t.Error("a window that had the focus stays")
	}
	if blurred(5, 5, no) {
		t.Error("the quiet window is closed for the one before")
	}
	if !blurred(6, 5, no) { // an AI question took it over, with the focus
		t.Error("a window that had the focus stays")
	}
	if blurred(7, 0, func(s *AppService) bool { s.quiet.shown.Add(1); return false }) {
		t.Error("a window shown while the event was looked into is closed for it")
	}
}
