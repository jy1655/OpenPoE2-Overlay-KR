package app

import (
	"testing"
	"time"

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
		s.showAsked(asked, overlay.Snapshot{Error: "the item before"})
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

	s.showAsked(s.captures.Add(1), overlay.Snapshot{Error: "newest"})
	if got := s.GetOverlaySnapshot(); got.Error != "newest" {
		t.Errorf("shown %+v", got)
	}
}

func TestACaptureIsDroppedOnceThePlayerIsElsewhere(t *testing.T) {
	s := priceWindow(t)
	asked := s.captures.Add(1)
	for _, tc := range []struct {
		mode            string
		elsewhere, late bool
	}{
		{overlay.CloseOnClick, false, false},
		{overlay.CloseOnClick, true, true}, // the window would take the focus there
		{overlay.CloseOnMovement, true, true},
		{overlay.CloseManually, true, false}, // takes none, and stays open there
	} {
		s.settings.value.CloseMode = tc.mode
		if got := s.comesTooLate(asked, tc.elsewhere); got != tc.late {
			t.Errorf("%+v: too late %t", tc, got)
		}
	}
	s.captures.Add(1)
	if !s.comesTooLate(asked, false) {
		t.Error("superseded, and still shown")
	}
}

// A window shown beside the game's focus never had it. An event that it lost
// the focus was the window's before, for another item.
func TestALateBlurLeavesTheNextPriceOpen(t *testing.T) {
	s := priceWindow(t)
	s.settings.value.CloseMode = overlay.CloseOnClick
	s.quiet.shown.Store(4)
	if !s.closesOnBlur() {
		t.Error("a window that had the focus stays")
	}
	s.quiet.shown.Store(5)
	s.quiet.watched.Store(5)
	if s.closesOnBlur() {
		t.Error("the quiet window is closed for the one before")
	}
	s.quiet.shown.Store(6) // an AI question took it over, with the focus
	if !s.closesOnBlur() {
		t.Error("a window that had the focus stays")
	}
}
