package app

import (
	"strings"
	"testing"

	"poe2filter/internal/overlay"
)

func TestCampaignLayoutFollowsTheArea(t *testing.T) {
	// A part of an area logged under its own id has its own pictures.
	if l, ok := campaignLayout("G2_12_1"); !ok || len(l.Pictures) == 0 || !strings.Contains(l.Pictures[0].URL, "G2_12_1") {
		t.Fatalf("G2_12_1: %+v %v", l, ok)
	}
	// A map: no pictures, its PoE2DB page.
	if l, ok := campaignLayout("MapWaywardIsle_NoBoss"); !ok || len(l.Pictures) != 0 || !strings.HasPrefix(l.Page, "https://poe2db.tw/kr/") || !strings.Contains(l.Wiki, "Area:MapWaywardIsle") {
		t.Fatalf("map: %+v %v", l, ok)
	}
	if _, ok := campaignLayout("HideoutFelled"); ok {
		t.Fatal("a hideout has a layout")
	}
}

func TestCampaignLayoutStepsAndSizesTheBox(t *testing.T) {
	s := &AppService{}
	s.initFeatures()
	s.campaignGuide.campaignAreaEntered(overlay.Area{ID: "G1_2", Level: 2})
	v := s.campaignGuide.GetCampaignStatus()
	if v.Layout == nil || len(v.Layout.Pictures) < 3 || v.LayoutOn || v.LayoutAt != 0 {
		t.Fatalf("off: %+v", v)
	}
	if s.campaignGuide.campaignBoxTall() != campaignBoxHeight {
		t.Fatal("off: tall box")
	}
	s.settings.value.CampaignLayout = true
	if v := s.campaignGuide.GetCampaignStatus(); !v.LayoutOn {
		t.Fatal("on, with pictures: not shown")
	}
	if tall := s.campaignGuide.campaignBoxTall(); tall != campaignBoxHeight+campaignLayoutHeight {
		t.Fatalf("box %d high", tall)
	}
	n := len(v.Layout.Pictures)
	s.campaignGuide.StepCampaignLayout(-1)
	if at := s.campaignGuide.GetCampaignStatus().LayoutAt; at != n-1 {
		t.Fatalf("back from the first: %d, want %d", at, n-1)
	}
	s.campaignGuide.StepCampaignLayout(1)
	if at := s.campaignGuide.GetCampaignStatus().LayoutAt; at != 0 {
		t.Fatalf("round to the first: %d", at)
	}
	s.campaignGuide.StepCampaignLayout(1)
	// A new area starts at its first picture; one without pictures keeps
	// the box short whatever the setting.
	s.campaignGuide.campaignAreaEntered(overlay.Area{ID: "G1_town", Level: 2})
	if v := s.campaignGuide.GetCampaignStatus(); v.LayoutOn || v.LayoutAt != 0 || v.Layout == nil || v.Layout.Page == "" {
		t.Fatalf("town: %+v", v)
	}
	if h := s.campaignGuide.campaignBoxTall(); h != campaignBoxHeight {
		t.Fatalf("town box %d high", h)
	}
}
