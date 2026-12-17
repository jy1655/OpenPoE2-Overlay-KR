package app

import (
	"image"
	"log"
	"maps"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"poe2filter/internal/overlay"
)

// A price window opened over the game leaves the keyboard with it: the game
// then sees the Alt of the next shortcut, so that item too is copied under
// it. A click in the window gives the window the focus, and from then on it
// behaves like any other.

const quietEscape = "Escape"

// quietPrice follows the price window shown beside the game's focus.
type quietPrice struct {
	shown   atomic.Int64 // counts the showings of the price window
	watched atomic.Int64 // the showing closeQuietOverlay closes, 0 when none
	mu      sync.Mutex   // guards holder and the Escape shortcut
	holder  int64        // the showing that holds Escape, 0 when none does
}

// opensQuietly tells whether the price window leaves the focus to the game.
// The other closing modes never take it (SetPassivePrice), and the AI
// question is there to be typed in.
func opensQuietly(closeMode, snapMode string, inGame bool) bool {
	return closeMode == overlay.CloseOnClick && snapMode != "ai" && inGame
}

// closeQuietOverlay closes price window number shown while the game has the
// focus, for what would have taken the focus from it: a click outside it,
// Escape, or another program coming to the front. Escape is held as a
// shortcut meanwhile, so it closes this window and not the game's panels.
func (s *AppService) closeQuietOverlay(shown int64) {
	defer s.quiet.watched.CompareAndSwap(shown, 0)
	hwnd := uintptr(s.overlayWindow.NativeWindow())
	holdsEscape := s.holdQuietEscape(shown)
	defer s.releaseQuietEscape(shown)
	held, escapeHeld := overlay.MouseButtonDown(), overlay.EscapeDown()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		front := overlay.ForegroundWindow()
		if s.quiet.shown.Load() != shown || !overlay.WindowVisible(hwnd) || front == hwnd {
			return
		}
		down := overlay.MouseButtonDown()
		clickedOutside := false
		if down && !held {
			x, y, ok := overlay.CursorPosition()
			r, known := overlay.WindowRect(hwnd)
			clickedOutside = ok && known && !image.Pt(x, y).In(r)
		}
		held = down
		escape := overlay.EscapeDown()
		escaped := !holdsEscape && escape && !escapeHeld
		escapeHeld = escape
		away := front != 0 && !overlay.IsGameWindow(front) && !s.overGame(front)
		if clickedOutside || away || escaped {
			s.hideShowing(shown)
			return
		}
	}
}

// inAnotherProgram tells whether window front is neither the game's nor ours.
func inAnotherProgram(front uintptr) bool {
	return front != 0 && !overlay.IsGameWindow(front) && overlay.WindowPID(front) != uint32(os.Getpid())
}

// comesTooLate tells whether what a capture read is no longer to be shown:
// something newer was asked for, or the player is in another program, which
// the window would take the focus from. One closed by hand takes none and
// stays open there (watchGameFocus).
func (s *AppService) comesTooLate(asked int64, mode string, elsewhere bool) bool {
	return s.captures.Load() != asked || elsewhere && s.closeModeFor(mode) != overlay.CloseManually
}

// priceBlurred closes the price window for having lost the focus. One that
// never had it is closed by closeQuietOverlay: the event is then late and
// meant the window shown before, for another item.
func (s *AppService) priceBlurred(focused func() bool) {
	shown := s.quiet.shown.Load()
	if shouldClosePrice(s.priceCloseMode(), priceBlur) && s.quiet.watched.Load() != shown && !focused() {
		s.hideShowing(shown)
	}
}

// holdQuietEscape takes Escape for showing number shown. It reports false
// when the key belongs to another shortcut or program, or when a newer
// showing has begun.
func (s *AppService) holdQuietEscape(shown int64) bool {
	s.quiet.mu.Lock()
	defer s.quiet.mu.Unlock()
	if s.quiet.shown.Load() != shown {
		return false
	}
	if s.quiet.holder != 0 {
		// Taken anew: a late press of the old one must not answer for this.
		s.giveEscapeBack()
	}
	if s.app.GlobalShortcut.IsRegistered(quietEscape) ||
		s.app.GlobalShortcut.Register(quietEscape, func() { s.hideShowing(shown) }) != nil {
		return false
	}
	s.quiet.holder = shown
	return true
}

// releaseQuietEscape gives Escape back unless a newer showing took it over.
func (s *AppService) releaseQuietEscape(shown int64) {
	s.quiet.mu.Lock()
	defer s.quiet.mu.Unlock()
	if s.quiet.holder != shown {
		return
	}
	s.giveEscapeBack()
}

// giveEscapeBack wants quiet.mu held.
func (s *AppService) giveEscapeBack() {
	s.quiet.holder = 0
	if err := s.app.GlobalShortcut.Unregister(quietEscape); err != nil {
		log.Printf("overlay: Escape was not given back: %v", err)
	}
}

// hideShowing closes the price window if it still is showing number shown,
// and not what was opened in it since.
func (s *AppService) hideShowing(shown int64) {
	s.showing.Lock()
	defer s.showing.Unlock()
	if s.quiet.shown.Load() == shown {
		s.HideOverlay()
	}
}

// subscribePriceStart tells the open price window what the next item starts
// with (Settings → Price check).
func (s *AppService) subscribePriceStart(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if s.eventsAvailable() && !maps.Equal(old.PriceStart, next.PriceStart) {
			s.emit("price-start", next.PriceStart)
		}
	})
}
