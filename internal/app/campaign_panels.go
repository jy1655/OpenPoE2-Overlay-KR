package app

import (
	"context"
	"image"
	"sync"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
)

// The campaign box gives way to the game's panels: while the inventory is
// open (and so the stash, a vendor or a trade, which open it beside them)
// the box is hidden, as POE2WAY hides its guide. Whether the inventory is
// open is read off the screen, the way the automatic inventory scan reads
// it (invscan.Shown on the inventory's grid); the game's memory is never
// read. The character, skill and passive panels are not told apart: they
// have no grid to find.

const (
	// panelPollOpen is the pace while the box is up and could need to give
	// way: a panel should hide it within a moment of opening.
	panelPollOpen = 400 * time.Millisecond
	// panelPollIdle is the pace while there is nothing to hide.
	panelPollIdle = time.Second
	// panelClosedReads is how many reads in a row must find the inventory
	// closed before the box shows again: one read misses the grid while the
	// panel slides or a tooltip covers it, and the box would flicker.
	panelClosedReads = 2
)

// panelHider follows the reads of the inventory panel and says whether the
// box should be hidden: at once when a read finds the panel open, and again
// shown after panelClosedReads reads in a row find it closed.
type panelHider struct {
	mu     sync.Mutex
	hidden bool
	closed int
}

// Hidden tells whether the box is hidden for an open panel.
func (h *panelHider) Hidden() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hidden
}

// observe takes one read (open: the panel showed) and tells whether the box
// is to be hidden or shown anew.
func (h *panelHider) observe(open bool) (changed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if open {
		h.closed = 0
		changed, h.hidden = !h.hidden, true
		return changed
	}
	if !h.hidden {
		return false
	}
	h.closed++
	if h.closed < panelClosedReads {
		return false
	}
	h.hidden, h.closed = false, 0
	return true
}

// reset forgets the panel (the box is off, the game is not in front, the
// player keeps the box over the panels) and tells whether it was hidden.
func (h *panelHider) reset() (changed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	changed = h.hidden
	h.hidden, h.closed = false, 0
	return changed
}

// panelDetector reads whether the inventory panel is open; ok false when it
// could not look (no game window, the screen not read).
type panelDetector interface {
	inventoryOpen() (open, ok bool)
}

// screenPanels reads the inventory panel off the screen.
type screenPanels struct{ s *AppService }

func (d screenPanels) inventoryOpen() (open, ok bool) {
	s := d.s
	client, ok := overlay.GameClient()
	if !ok || client.Dx() <= 0 || client.Dy() <= 0 {
		return false, false
	}
	// The automatic scan reads the same part of the screen; a read of ours
	// while it reads would put boxes it keeps out of its picture back in.
	if !s.autoScan.mu.TryLock() {
		return false, false
	}
	defer s.autoScan.mu.Unlock()
	area, local := inventoryReadArea(client)
	back := s.boxesOutOfRead(area)
	img, err := overlay.CaptureScreenRect(area)
	back()
	if err != nil {
		return false, false
	}
	pic := invscan.FromImage(img, img.Bounds())
	return invscan.Shown(pic, invscan.Align(pic, local)), true
}

// inventoryReadArea is the part of the screen a read of the inventory takes
// (the grid where it should be in client, with a margin for invscan.Align),
// and the grid's guess within it.
func inventoryReadArea(client image.Rectangle) (image.Rectangle, invscan.Grid) {
	guess := invscan.InventoryGuess(client.Dx(), client.Dy())
	margin := guess.Cell * 0.3
	area := image.Rect(
		client.Min.X+int(guess.X-margin), client.Min.Y+int(guess.Y-margin),
		client.Min.X+int(guess.X+float64(guess.Cols)*guess.Cell+margin), client.Min.Y+int(guess.Y+float64(guess.Rows)*guess.Cell+margin))
	local := guess
	local.X, local.Y = margin, margin
	return area, local
}

func (s *AppService) campaignPanelLoop(ctx context.Context) {
	det := screenPanels{s}
	for {
		wait := s.campaignPanelTick(s.campaignPanelWatched(), det)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// campaignPanelWatched tells whether the box could be over the game now and
// so needs to give way to an open panel.
func (s *AppService) campaignPanelWatched() bool {
	if !s.campaignBoxOn() || s.campaignOverPanels() || s.campaignPlacing.Load() || !s.boxesShown.Load() {
		return false
	}
	id, _ := s.campaignArea.Load().(string)
	return campaignKnown(id) && overlay.IsGameWindow(overlay.ForegroundWindow())
}

// campaignPanelTick reads the panel once while watched, hides or shows the
// box when that changes, and says when to look again.
func (s *AppService) campaignPanelTick(watched bool, det panelDetector) time.Duration {
	if !watched {
		if s.campaignPanels.reset() {
			s.syncCampaignBox()
		}
		return panelPollIdle
	}
	open, ok := det.inventoryOpen()
	if !ok {
		return panelPollOpen
	}
	if s.campaignPanels.observe(open) {
		s.syncCampaignBox()
	}
	return panelPollOpen
}

func (s *AppService) campaignOverPanels() bool {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlaySettings.CampaignOverPanels
}

// SetCampaignOverPanels keeps the campaign box shown over the inventory and
// stash panels (on), or lets it give way to them (off, the default).
func (s *AppService) SetCampaignOverPanels(on bool) error {
	next := s.GetOverlaySettings()
	next.CampaignOverPanels = on
	_, err := s.SaveOverlaySettings(next)
	return err
}
