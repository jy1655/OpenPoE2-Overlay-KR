package app

import (
	"image"
	"log"

	"poe2filter/internal/atlas"
	"poe2filter/internal/campaign"
	"poe2filter/internal/overlay"
)

// The campaign box lies over the game while the player is in a campaign
// area and says what to watch for there, following the game's log; in an
// endgame map it shows the map's biomes, boss and the resistances the boss
// calls for. Elsewhere (hideouts, towns, areas neither knows) it is hidden,
// and while the inventory is open (stash, vendor) too, unless the player
// keeps it over the panels (see campaign_panels.go).

// The box's window size in window pixels: a note's wrapped lines must fit
// (see the guide's test). The window stays this size and the box inside it
// is only as tall as its notes; the rest is see-through and lets clicks by.
const (
	campaignBoxWidth  = 340
	campaignBoxHeight = 330
)

// CampaignStatusView is what the campaign box shows: the area the player is
// in, with its act (Area nil when it is not a campaign area), or the
// endgame map (Map nil when it is not one).
type CampaignStatusView struct {
	On      bool           `json:"on"`
	Placing bool           `json:"placing"`
	Area    *campaign.Area `json:"area"`
	Map     *atlas.Map     `json:"map"`
	ActID   string         `json:"actId"`
	ActEN   string         `json:"actEn"`
	ActTR   string         `json:"actTr"`
	ActKO   string         `json:"actKo"`
	// Layout is what is known of the area's or map's layout (pictures,
	// pages), nil when nothing; LayoutOn says the box shows the pictures,
	// LayoutAt which one (campaign_layout.go).
	Layout   *campaign.Layout `json:"layout"`
	LayoutOn bool             `json:"layoutOn"`
	LayoutAt int              `json:"layoutAt"`
}

// GetCampaignGuide returns the whole campaign, for the tracker.
func (s *AppService) GetCampaignGuide() campaign.Guide {
	return *campaign.Load()
}

// GetCampaignStatus returns what the campaign box shows.
func (s *AppService) GetCampaignStatus() CampaignStatusView {
	id, _ := s.campaignArea.Load().(string)
	v := CampaignStatusView{On: s.campaignBoxOn(), Placing: s.campaignPlacing.Load()}
	if a, act, ok := campaign.Find(id); ok {
		v.Area, v.ActID, v.ActEN, v.ActTR, v.ActKO = &a, act.ID, act.EN, act.TR, act.KO
	} else if m, ok := atlas.Find(id); ok {
		v.Map = &m
	}
	if l, ok := campaignLayout(id); ok {
		v.Layout = &l
		v.LayoutOn = s.campaignLayoutOn() && len(l.Pictures) > 0
		v.LayoutAt = min(int(s.campaignLayoutAt.Load()), max(len(l.Pictures)-1, 0))
	}
	return v
}

// campaignKnown tells whether the box has something to say about area id.
func campaignKnown(id string) bool {
	if _, _, ok := campaign.Find(id); ok {
		return true
	}
	_, ok := atlas.Find(id)
	return ok
}

// SetCampaignBox shows or hides the campaign box over the game.
func (s *AppService) SetCampaignBox(on bool) error {
	return s.updateCampaignBox(&on)
}

// A nil value toggles the current setting under the same lock as its write.
func (s *AppService) updateCampaignBox(on *bool) error {
	s.overlayMu.Lock()
	next := s.overlaySettings
	next.CampaignBox = !next.CampaignBox
	if on != nil {
		next.CampaignBox = *on
	}
	if err := overlay.SaveSettings(s.overlaySettingsPath, next); err != nil {
		s.overlayMu.Unlock()
		return err
	}
	s.overlaySettings = next
	s.overlayMu.Unlock()
	s.placeCampaign()
	s.campaignChanged()
	if s.app != nil {
		s.app.Event.Emit("campaign-box-enabled", next.CampaignBox)
	}
	return nil
}

func (s *AppService) campaignBoxOn() bool {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlaySettings.Enabled && s.overlaySettings.CampaignBox
}

// campaignAreaEntered follows the game into an area.
func (s *AppService) campaignAreaEntered(a overlay.Area) {
	if prev, _ := s.campaignArea.Load().(string); prev == a.ID {
		return
	}
	s.campaignArea.Store(a.ID)
	s.campaignLayoutAt.Store(0)
	s.campaignChanged()
}

// placeCampaign takes the player's area from the game's log: nothing told
// the app of it while the app was closed or the log was not followed.
func (s *AppService) placeCampaign() {
	if !s.campaignBoxOn() {
		return
	}
	if path, _ := s.gameLog.Load().(string); path != "" {
		if a, ok := overlay.CurrentArea(path); ok {
			s.campaignAreaEntered(a)
		}
	}
}

func (s *AppService) campaignChanged() {
	if s.app != nil {
		s.app.Event.Emit("campaign-status", s.GetCampaignStatus())
	}
	s.syncCampaignBox()
}

// syncCampaignBox shows the box over the game while it is the active window,
// the box is on, the player is in a campaign area or a map and no panel it
// gives way to is open, and hides it otherwise.
func (s *AppService) syncCampaignBox() {
	defer s.syncGrip("campaign")
	w := s.campaignBoxWindow
	if w == nil || s.campaignPlacing.Load() || s.boxMoving("campaign") {
		return
	}
	id, _ := s.campaignArea.Load().(string)
	if !campaignKnown(id) || !s.campaignBoxOn() || !s.boxesShown.Load() || s.campaignPanels.Hidden() {
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	client, ok := overlay.GameClient()
	if !ok {
		return
	}
	showOver(w, s.campaignBoxRect(client))
	giveFocusBack(w)
}

// campaignBoxRect is the box's place in client for the current settings.
func (s *AppService) campaignBoxRect(client image.Rectangle) image.Rectangle {
	s.overlayMu.RLock()
	st := s.overlaySettings
	s.overlayMu.RUnlock()
	dpi := 1.0
	if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
		dpi = float64(screen.ScaleFactor)
	}
	return boxRect(client, st.CampaignCorner, st.CampaignX, st.CampaignY, dpi, campaignBoxWidth, s.campaignBoxTall())
}

// campaignBoxTall is the box window's height in window pixels: taller while
// it shows a layout picture.
func (s *AppService) campaignBoxTall() int {
	if s.campaignLayoutShown() {
		return campaignBoxHeight + campaignLayoutHeight
	}
	return campaignBoxHeight
}

// PlaceCampaignBox starts placing the campaign box over the game.
func (s *AppService) PlaceCampaignBox() string {
	w := s.campaignBoxWindow
	if w == nil {
		return PlaceNoGame
	}
	client, ok := overlay.GameClient()
	if !ok {
		return PlaceNoGame
	}
	s.campaignPlacing.Store(true)
	w.SetIgnoreMouseEvents(false)
	showOver(w, s.campaignBoxRect(client))
	s.campaignChanged()
	return PlaceOK
}

// FinishCampaignBoxPlace ends placing; with save, the box keeps the place it
// was dragged to, as a share of the game's client area.
func (s *AppService) FinishCampaignBoxPlace(save bool) {
	w := s.campaignBoxWindow
	if w == nil || !s.campaignPlacing.Load() {
		return
	}
	if save {
		r, okWin := overlay.WindowRect(uintptr(w.NativeWindow()))
		client, okGame := overlay.GameClient()
		if okWin && okGame && client.Dx() > 0 && client.Dy() > 0 {
			next := s.GetOverlaySettings()
			next.CampaignCorner = overlay.EarningsCustom
			next.CampaignX = float64(r.Min.X-client.Min.X) / float64(client.Dx())
			next.CampaignY = float64(r.Min.Y-client.Min.Y) / float64(client.Dy())
			if _, err := s.SaveOverlaySettings(next); err != nil {
				log.Printf("campaign box: save place: %v", err)
			}
		}
	}
	w.SetIgnoreMouseEvents(true)
	s.campaignPlacing.Store(false)
	w.Hide()
	s.campaignChanged()
}
