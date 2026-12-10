package app

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
)

// The campaign box gives way to the game's panels: while the inventory is
// open (and so the stash, a vendor or a trade, which open it beside them),
// the character panel, the skills panel or the passive tree, the box is
// hidden, as POE2WAY hides its guide. Whether a panel is open is read off
// the screen: the inventory the way the automatic inventory scan reads it
// (invscan.Shown on the inventory's grid), the others by fixed marks of
// their frames (invscan.ReadPanels); the game's memory is never read. Each
// of the three others can be left out (CampaignOverCharacter, ...), and
// since their marks were measured on players' screenshots rather than on
// the Korean client, they hide the box only after panelOpenReads reads in
// a row find them.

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
	// panelOpenReads is how many reads in a row must find the character or
	// skills panel or the passive tree before the box gives way: a
	// passing look-alike on the screen should not hide it.
	panelOpenReads = 2
)

// panelHider follows the reads of the inventory panel and says whether the
// box should be hidden: at once when a read finds the panel open, and again
// shown after panelClosedReads reads in a row find it closed.
type panelHider struct {
	mu     sync.Mutex
	hidden bool
	closed int
	likely int // reads in a row that found a panel read less surely
}

// Hidden tells whether the box is hidden for an open panel.
func (h *panelHider) Hidden() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hidden
}

// observe takes one read (sure: the inventory showed; likely: another
// panel showed, which counts once panelOpenReads reads in a row find one or
// while the box is already hidden) and tells whether the box is to be
// hidden or shown anew.
func (h *panelHider) observe(sure, likely bool) (changed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if likely {
		h.likely++
	} else {
		h.likely = 0
	}
	if sure || likely && (h.hidden || h.likely >= panelOpenReads) {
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
	h.hidden, h.closed, h.likely = false, 0, 0
	return changed
}

// panelKinds are the panels besides the inventory the box gives way to.
type panelKinds struct{ character, skills, passives bool }

func (k panelKinds) any() bool { return k.character || k.skills || k.passives }

// hides tells whether the box gives way to panel p.
func (k panelKinds) hides(p invscan.Panel) bool {
	switch p {
	case invscan.PanelCharacter:
		return k.character
	case invscan.PanelSkills:
		return k.skills
	case invscan.PanelLeft:
		// The frame both share, neither told: only when both give way.
		return k.character && k.skills
	case invscan.PanelPassives:
		return k.passives
	}
	return false
}

// panelRead is one read of the screen: whether the inventory is open, and
// which other panel is (invscan.PanelNone when none, or not looked for).
type panelRead struct {
	inventory bool
	other     invscan.Panel
}

// panelDetector reads which panels are open, looking for the others only
// when the inventory is closed and want has any; ok false when it could not
// look (no game window, the screen not read).
type panelDetector interface {
	panelsOpen(want panelKinds) (r panelRead, ok bool)
}

// screenPanels reads the panels off the screen.
type screenPanels struct{ s *AppService }

func (d screenPanels) panelsOpen(want panelKinds) (r panelRead, ok bool) {
	s := d.s
	client, ok := overlay.GameClient()
	if !ok || client.Dx() <= 0 || client.Dy() <= 0 {
		return r, false
	}
	// The automatic scan reads the same part of the screen; a read of ours
	// while it reads would put boxes it keeps out of its picture back in.
	if !s.autoScan.mu.TryLock() {
		return r, false
	}
	defer s.autoScan.mu.Unlock()
	area, local := inventoryReadArea(client)
	back := s.boxesOutOfRead(area)
	img, err := overlay.CaptureScreenRect(area)
	back()
	if err != nil {
		return r, false
	}
	pic := invscan.FromImage(img, img.Bounds())
	if r.inventory = invscan.Shown(pic, invscan.Align(pic, local)); r.inventory || !want.any() {
		return r, true
	}
	grab := func(part image.Rectangle) (invscan.Img, bool) {
		at := part.Add(client.Min)
		back := s.boxesOutOfRead(at)
		img, err := overlay.CaptureScreenRect(at)
		back()
		if err != nil {
			return invscan.Img{}, false
		}
		return invscan.FromImage(img, img.Bounds()), true
	}
	r.other, ok = invscan.ReadPanels(client.Dx(), client.Dy(), grab)
	return r, ok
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
	if !s.campaignBoxOn() || s.campaignOverPanels() || s.boxes["campaign"].isPlacing() || !s.boxesShown.Load() {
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
	want := s.campaignPanelKinds()
	r, ok := det.panelsOpen(want)
	if !ok {
		return panelPollOpen
	}
	if s.campaignPanels.observe(r.inventory, want.hides(r.other)) {
		s.syncCampaignBox()
	}
	return panelPollOpen
}

// campaignPanelKinds are the panels besides the inventory the box gives way
// to, as the settings say.
func (s *AppService) campaignPanelKinds() panelKinds {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	st := s.overlaySettings
	return panelKinds{character: !st.CampaignOverCharacter, skills: !st.CampaignOverSkills, passives: !st.CampaignOverPassives}
}

// SetCampaignOverPanel keeps the campaign box shown over one of the other
// panels ("character", "skills", "passives") (on), or lets it give way to it
// (off, the default).
func (s *AppService) SetCampaignOverPanel(panel string, on bool) error {
	next := s.GetOverlaySettings()
	switch panel {
	case "character":
		next.CampaignOverCharacter = on
	case "skills":
		next.CampaignOverSkills = on
	case "passives":
		next.CampaignOverPassives = on
	default:
		return errors.New("unknown panel")
	}
	_, err := s.SaveOverlaySettings(next)
	return err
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
