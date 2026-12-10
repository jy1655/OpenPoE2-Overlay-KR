package app

import (
	"testing"

	"poe2filter/internal/overlay"
)

// fakePanels plays back reads of the inventory panel.
type fakePanels struct {
	reads []bool // open, one per read
	fail  bool
	n     int
}

func (f *fakePanels) inventoryOpen() (bool, bool) {
	if f.fail || f.n >= len(f.reads) {
		return false, false
	}
	open := f.reads[f.n]
	f.n++
	return open, true
}

func TestPanelHiderHidesAtOnceAndShowsAfterClosedReads(t *testing.T) {
	var h panelHider
	steps := []struct {
		open, changed, hidden bool
	}{
		{false, false, false}, // closed: nothing to do
		{true, true, true},    // opened: hide at once
		{true, false, true},   // still open
		{false, false, true},  // one closed read may be the panel sliding
		{true, false, true},   // open again: the count starts over
		{false, false, true},
		{false, true, false}, // two closed reads in a row: show
		{false, false, false},
	}
	for i, st := range steps {
		if changed := h.observe(st.open); changed != st.changed || h.Hidden() != st.hidden {
			t.Fatalf("step %d (open %v): changed %v hidden %v, want %v %v", i, st.open, changed, h.Hidden(), st.changed, st.hidden)
		}
	}
	h.observe(true)
	if !h.reset() || h.Hidden() {
		t.Fatal("reset of a hidden box should show it")
	}
	if h.reset() {
		t.Fatal("reset of a shown box changes nothing")
	}
}

func TestCampaignPanelTickFollowsTheDetector(t *testing.T) {
	s := &AppService{}
	det := &fakePanels{reads: []bool{false, true, true, false, false}}
	want := []bool{false, true, true, true, false}
	for i, hidden := range want {
		if wait := s.campaignPanelTick(true, det); wait != panelPollOpen {
			t.Fatalf("read %d: wait %v", i, wait)
		}
		if s.campaignPanels.Hidden() != hidden {
			t.Fatalf("read %d: hidden %v, want %v", i, s.campaignPanels.Hidden(), hidden)
		}
	}
	// A read that fails changes nothing.
	s.campaignPanelTick(true, &fakePanels{reads: []bool{true}})
	s.campaignPanelTick(true, &fakePanels{fail: true})
	if !s.campaignPanels.Hidden() {
		t.Fatal("a failed read showed the box")
	}
	// Nothing to watch (box off, game not in front, kept over the panels):
	// the box no longer hides, and the detector is not read.
	idle := &fakePanels{reads: []bool{true}}
	if wait := s.campaignPanelTick(false, idle); wait != panelPollIdle || s.campaignPanels.Hidden() || idle.n != 0 {
		t.Fatalf("unwatched: wait %v hidden %v reads %d", wait, s.campaignPanels.Hidden(), idle.n)
	}
}

func TestCampaignPanelsWatchedNeedsTheBoxAndTheSwitch(t *testing.T) {
	s := &AppService{}
	s.boxesShown.Store(true)
	s.overlaySettings.Enabled, s.overlaySettings.CampaignBox = true, true
	s.campaignAreaEntered(overlay.Area{ID: "MapWaywardIsle", Level: 79})
	// No game window in a test: never watched, whatever the settings.
	if s.campaignPanelWatched() {
		t.Fatal("watched without a game window")
	}
	s.overlaySettings.CampaignOverPanels = true
	if !s.campaignOverPanels() {
		t.Fatal("the switch is not read")
	}
}

func TestCampaignStatusShowsTheMap(t *testing.T) {
	s := &AppService{}
	s.campaignAreaEntered(overlay.Area{ID: "MapWaywardIsle_NoBoss", Level: 79})
	v := s.GetCampaignStatus()
	if v.Area != nil || v.Map == nil || v.Map.ID != "MapWaywardIsle" || v.Map.KO == "" {
		t.Fatalf("in a map: %+v", v)
	}
	if !campaignKnown("MapWaywardIsle") || !campaignKnown("G1_1") || campaignKnown("HideoutFelled") || campaignKnown("") {
		t.Fatal("campaignKnown")
	}
	s.campaignAreaEntered(overlay.Area{ID: "G3_3", Level: 34})
	if v := s.GetCampaignStatus(); v.Map != nil || v.Area == nil {
		t.Fatalf("back in the campaign: %+v", v)
	}
}
