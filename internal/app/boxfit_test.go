package app

import (
	"image"
	"testing"

	"poe2filter/internal/overlay"
)

// A box reaches the game's lower edge with what it draws, not with the room
// it might need, and moves up only as far as a longer text asks.
func TestBoxReachesTheLowerEdge(t *testing.T) {
	client := image.Rect(0, 0, 3840, 2160)
	at := func(height int) image.Rectangle {
		return boxRect(client, overlay.EarningsCustom, 0.3, 0.95, 1.5, campaignBoxWidth, height)
	}
	if r := at(60); r.Min.Y != 2052 || r.Max.Y != 2142 {
		t.Errorf("short notes: %v", r)
	}
	if r := at(200); r.Max.Y != 2160 || r.Dy() != 300 {
		t.Errorf("long notes: %v", r)
	}
	s := testBoxes("campaign", "speedrun", "loot")
	s.settings.value = overlay.DefaultSettings()
	height := func(box string) int { return s.boxHeight(box, campaignBoxHeight) }
	if h := height("campaign"); h != boxStartHeight {
		t.Errorf("before the page told: %d", h)
	}
	s.FitBox("campaign", 48)
	if h := height("campaign"); h != 48 {
		t.Errorf("told 48: %d", h)
	}
	if r := s.campaignGuide.campaignBoxRect(client); r.Dy() != 48 {
		t.Errorf("the campaign box is %d tall, its page said 48", r.Dy())
	}
	s.boxes["campaign"].placing.Store(true)
	if h := height("campaign"); h != boxPlaceHeight {
		t.Errorf("placing: %d", h)
	}
	s.boxes["campaign"].placing.Store(false)
	s.FitBox("campaign", 5000)
	if h := height("campaign"); h != campaignBoxHeight {
		t.Errorf("too tall: %d", h)
	}
	s.FitBox("speedrun", 70)
	if r := s.speedrun.speedrunBoxRect(client); r.Dy() != 70 {
		t.Errorf("the speedrun box is %d tall, its page said 70", r.Dy())
	}
	s.FitBox("loot", 10)
	if len(s.boxDrag.heights) != 2 {
		t.Errorf("a box of a fixed size was resized: %v", s.boxDrag.heights)
	}
}
