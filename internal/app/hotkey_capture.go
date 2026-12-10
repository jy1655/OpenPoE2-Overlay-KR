package app

import "poe2filter/internal/overlay"

// Recording temporarily releases our registrations so Windows delivers even
// the existing combination to the focused input. Blur restores them.
func (s *AppService) SetHotkeyCapture(active bool) error {
	s.overlayMu.Lock()
	if s.rebindOverlay == nil || s.hotkeyCapture == active {
		s.overlayMu.Unlock()
		return nil
	}
	settings := s.overlaySettings
	var err error
	if active {
		err = s.rebindOverlay(settings, overlay.Settings{})
	} else {
		err = s.rebindOverlay(overlay.Settings{}, settings)
	}
	if err == nil {
		s.hotkeyCapture = active
	}
	s.overlayMu.Unlock()
	s.syncChatShortcuts() // recording is ready only after game-only keys are released too
	return err
}
