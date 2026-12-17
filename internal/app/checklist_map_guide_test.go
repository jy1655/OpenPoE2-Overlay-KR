package app

import (
	"testing"

	"poe2filter/internal/overlay"
)

// The maps patch 1.0.0c brought back are logged under their own ids; a log
// line for one puts its Korean name and a boss in the map guide.
func TestNewMapInTheLogShowsItsKoreanNameAndBoss(t *testing.T) {
	s := &AppService{}
	s.initFeatures()
	for id, ko := range map[string]string{"MapCabaret": "카바레", "MapCloister": "회랑", "MapWharf": "부두"} {
		a, ok := overlay.ParseArea(`2026/12/17 21:00:00 1 a [DEBUG Client 2] Generating level 80 area "` + id + `" with seed 4242`)
		if !ok {
			t.Fatalf("%s: log line not read", id)
		}
		if !campaignKnown(a.ID) {
			t.Errorf("%s: the guide has nothing to show", id)
		}
		s.campaignGuide.campaignAreaEntered(a)
		v := s.campaignGuide.GetCampaignStatus()
		if v.Map == nil || v.Area != nil || v.Map.KO != ko || len(v.Map.Bosses) == 0 || v.Map.Bosses[0].Name == "" {
			t.Errorf("%s: guide shows %+v, want %s with a boss", id, v.Map, ko)
		}
	}
}
