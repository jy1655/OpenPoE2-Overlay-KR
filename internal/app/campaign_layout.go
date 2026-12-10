package app

import (
	"strings"

	"poe2filter/internal/atlas"
	"poe2filter/internal/campaign"
	"poe2filter/internal/overlay"
)

// The campaign box's layout pictures ("지형도", as POE2WAY shows them): for
// a campaign area with pictures (campaign.LayoutOf) the box can show them
// under its title, one at a time, stepped through from the box's grip; the
// box itself still lets every click through. For an area or map without
// pictures the grip's button opens the area's page on PoE2DB (or poe2wiki)
// instead. Whether the pictures show is a setting (CampaignLayout).

// campaignLayoutHeight is how much taller the box's window grows while it
// shows a picture: the picture (fitted to the box's width) and its caption.
const campaignLayoutHeight = 350

// campaignGripWidth is the campaign box's grip's width in window pixels:
// it holds the layout buttons and the AI question beside the handle.
const campaignGripWidth = 170

// campaignLayout is the layout of the area or map the player is in, if any.
func campaignLayout(id string) (campaign.Layout, bool) {
	if a, _, ok := campaign.Find(id); ok {
		// A part of an area logged under its own id may have pictures of
		// its own (The Dreadnought's G2_12_1, G2_12_2).
		if l, ok := campaign.LayoutOf(id); ok {
			return l, true
		}
		return campaign.LayoutOf(a.ID)
	}
	if m, ok := atlas.Find(id); ok {
		var l campaign.Layout
		if m.Page != "" {
			l.Page = campaign.PoE2DBURL(m.Page)
		}
		l.Wiki = campaign.WikiURL("Area:" + strings.ReplaceAll(m.ID, "_", "~"))
		return l, true
	}
	return campaign.Layout{}, false
}

func (s *CampaignService) campaignLayoutOn() bool {
	return s.settings.Get().CampaignLayout
}

// campaignLayoutShown tells whether the box shows a picture now: the setting
// is on and the area has pictures.
func (s *CampaignService) campaignLayoutShown() bool {
	if !s.campaignLayoutOn() {
		return false
	}
	id, _ := s.campaignArea.Load().(string)
	l, _ := campaignLayout(id)
	return len(l.Pictures) > 0
}

// SetCampaignLayout shows the area's layout pictures in the campaign box (on)
// or hides them.
func (s *CampaignService) SetCampaignLayout(on bool) error {
	if _, err := s.settings.Update(func(next *overlay.Settings) { next.CampaignLayout = on }); err != nil {
		return err
	}
	return nil
}

// ToggleCampaignLayout is the grip's layout button: with pictures for the
// area it shows or hides them, and tells "pictures"; without, it opens the
// area's page and tells "page" (or "none" when there is no page either).
func (s *CampaignService) ToggleCampaignLayout() (string, error) {
	id, _ := s.campaignArea.Load().(string)
	l, _ := campaignLayout(id)
	if len(l.Pictures) > 0 {
		_, err := s.settings.Update(func(next *overlay.Settings) { next.CampaignLayout = !next.CampaignLayout })
		return "pictures", err
	}
	return s.openLayoutPage(l)
}

// OpenCampaignLayoutPage opens the page of the area or map the player is in
// on PoE2DB (poe2wiki when PoE2DB has none).
func (s *CampaignService) OpenCampaignLayoutPage() (string, error) {
	id, _ := s.campaignArea.Load().(string)
	l, _ := campaignLayout(id)
	return s.openLayoutPage(l)
}

func (s *CampaignService) openLayoutPage(l campaign.Layout) (string, error) {
	url := l.Page
	if url == "" {
		url = l.Wiki
	}
	if url == "" {
		return "none", nil
	}
	if err := s.openPage(url); err != nil {
		return "", err
	}
	return "page", nil
}

// StepCampaignLayout shows the next (delta 1) or previous (-1) picture of
// the area, going round.
func (s *CampaignService) StepCampaignLayout(delta int) {
	id, _ := s.campaignArea.Load().(string)
	l, _ := campaignLayout(id)
	n := len(l.Pictures)
	if n == 0 {
		return
	}
	for {
		at := s.campaignLayoutAt.Load()
		next := ((int(at)+delta)%n + n) % n
		if s.campaignLayoutAt.CompareAndSwap(at, int32(next)) {
			break
		}
	}
	s.campaignChanged()
}
