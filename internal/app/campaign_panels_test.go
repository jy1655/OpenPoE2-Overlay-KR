package app

import (
	"testing"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
)

// fakePanels plays back reads of the inventory panel (reads) or of the
// other panels (others, when set).
type fakePanels struct {
	reads  []bool // inventory open, one per read
	others []invscan.Panel
	fail   bool
	n      int
	wants  []panelKinds
}

func (f *fakePanels) panelsOpen(want panelKinds) (panelRead, bool) {
	f.wants = append(f.wants, want)
	if f.others != nil {
		if f.fail || f.n >= len(f.others) {
			return panelRead{}, false
		}
		p := f.others[f.n]
		f.n++
		return panelRead{other: p}, true
	}
	if f.fail || f.n >= len(f.reads) {
		return panelRead{}, false
	}
	open := f.reads[f.n]
	f.n++
	return panelRead{inventory: open}, true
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
		if changed := h.observe(st.open, false); changed != st.changed || h.Hidden() != st.hidden {
			t.Fatalf("step %d (open %v): changed %v hidden %v, want %v %v", i, st.open, changed, h.Hidden(), st.changed, st.hidden)
		}
	}
	h.observe(true, false)
	if !h.reset() || h.Hidden() {
		t.Fatal("reset of a hidden box should show it")
	}
	if h.reset() {
		t.Fatal("reset of a shown box changes nothing")
	}
}

func TestCampaignPanelTickFollowsTheDetector(t *testing.T) {
	s := &AppService{}
	s.initFeatures()
	det := &fakePanels{reads: []bool{false, true, true, false, false}}
	want := []bool{false, true, true, true, false}
	for i, hidden := range want {
		if wait := s.campaignGuide.campaignPanelTick(true, det); wait != panelPollOpen {
			t.Fatalf("read %d: wait %v", i, wait)
		}
		if s.campaignGuide.campaignPanels.Hidden() != hidden {
			t.Fatalf("read %d: hidden %v, want %v", i, s.campaignGuide.campaignPanels.Hidden(), hidden)
		}
	}
	// A read that fails changes nothing.
	s.campaignGuide.campaignPanelTick(true, &fakePanels{reads: []bool{true}})
	s.campaignGuide.campaignPanelTick(true, &fakePanels{fail: true})
	if !s.campaignGuide.campaignPanels.Hidden() {
		t.Fatal("a failed read showed the box")
	}
	// Nothing to watch (box off, game not in front, kept over the panels):
	// the box no longer hides, and the detector is not read.
	idle := &fakePanels{reads: []bool{true}}
	if wait := s.campaignGuide.campaignPanelTick(false, idle); wait != panelPollIdle || s.campaignGuide.campaignPanels.Hidden() || idle.n != 0 {
		t.Fatalf("unwatched: wait %v hidden %v reads %d", wait, s.campaignGuide.campaignPanels.Hidden(), idle.n)
	}
}

func TestCampaignPanelsWatchedNeedsTheBoxAndTheSwitch(t *testing.T) {
	s := &AppService{}
	s.initFeatures()
	s.boxesShown.Store(true)
	s.settings.value.Enabled, s.settings.value.CampaignBox = true, true
	s.campaignGuide.campaignAreaEntered(overlay.Area{ID: "MapWaywardIsle", Level: 79})
	// No game window in a test: never watched, whatever the settings.
	if s.campaignGuide.campaignPanelWatched() {
		t.Fatal("watched without a game window")
	}
	s.settings.value.CampaignOverPanels = true
	if !s.campaignGuide.campaignOverPanels() {
		t.Fatal("the switch is not read")
	}
}

func TestCampaignStatusShowsTheMap(t *testing.T) {
	s := &AppService{}
	s.initFeatures()
	s.campaignGuide.campaignAreaEntered(overlay.Area{ID: "MapWaywardIsle_NoBoss", Level: 79})
	v := s.campaignGuide.GetCampaignStatus()
	if v.Area != nil || v.Map == nil || v.Map.ID != "MapWaywardIsle" || v.Map.KO == "" {
		t.Fatalf("in a map: %+v", v)
	}
	if !campaignKnown("MapWaywardIsle") || !campaignKnown("G1_1") || campaignKnown("HideoutFelled") || campaignKnown("") {
		t.Fatal("campaignKnown")
	}
	s.campaignGuide.campaignAreaEntered(overlay.Area{ID: "G3_3", Level: 34})
	if v := s.campaignGuide.GetCampaignStatus(); v.Map != nil || v.Area == nil {
		t.Fatalf("back in the campaign: %+v", v)
	}
}

func TestPanelHiderWaitsForOtherPanels(t *testing.T) {
	var h panelHider
	steps := []struct {
		sure, likely, changed, hidden bool
	}{
		{false, true, false, false},  // one read of the character panel: wait
		{false, false, false, false}, // gone: the count starts over
		{false, true, false, false},
		{false, true, true, true},   // two in a row: hide
		{false, true, false, true},  // still open
		{true, false, false, true},  // the inventory beside it
		{false, false, false, true}, // one closed read
		{false, true, false, true},  // a hidden box stays hidden at once
		{false, false, false, true},
		{false, false, true, false}, // two closed reads: show
	}
	for i, st := range steps {
		if changed := h.observe(st.sure, st.likely); changed != st.changed || h.Hidden() != st.hidden {
			t.Fatalf("step %d: changed %v hidden %v, want %v %v", i, changed, h.Hidden(), st.changed, st.hidden)
		}
	}
}

func TestPanelKindsHides(t *testing.T) {
	all := panelKinds{true, true, true}
	for _, p := range []invscan.Panel{invscan.PanelCharacter, invscan.PanelSkills, invscan.PanelLeft, invscan.PanelPassives} {
		if !all.hides(p) {
			t.Errorf("all on: %v not hidden for", p)
		}
	}
	if all.hides(invscan.PanelNone) {
		t.Error("no panel hides the box")
	}
	noSkills := panelKinds{character: true, passives: true}
	if !noSkills.hides(invscan.PanelCharacter) || noSkills.hides(invscan.PanelSkills) {
		t.Error("per panel switches")
	}
	// The frame without the panel told: only when both give way.
	if noSkills.hides(invscan.PanelLeft) {
		t.Error("an untold left panel hid the box with the skills panel left out")
	}
	if (panelKinds{}).any() || !noSkills.any() {
		t.Error("any")
	}
}

func TestCampaignPanelTickFollowsOtherPanels(t *testing.T) {
	s := &AppService{}
	s.initFeatures()
	det := &fakePanels{others: []invscan.Panel{invscan.PanelPassives, invscan.PanelPassives, invscan.PanelNone, invscan.PanelNone}}
	want := []bool{false, true, true, false}
	for i, hidden := range want {
		s.campaignGuide.campaignPanelTick(true, det)
		if s.campaignGuide.campaignPanels.Hidden() != hidden {
			t.Fatalf("read %d: hidden %v, want %v", i, s.campaignGuide.campaignPanels.Hidden(), hidden)
		}
	}
	if w := det.wants[0]; !w.character || !w.skills || !w.passives {
		t.Fatalf("defaults: %+v", w)
	}
	// Left out in the settings, the passive tree no longer hides the box.
	s.settings.value.CampaignOverPassives = true
	det = &fakePanels{others: []invscan.Panel{invscan.PanelPassives, invscan.PanelPassives, invscan.PanelPassives}}
	for range 3 {
		s.campaignGuide.campaignPanelTick(true, det)
	}
	if s.campaignGuide.campaignPanels.Hidden() || det.wants[0].passives {
		t.Fatalf("passives left out: hidden %v want %+v", s.campaignGuide.campaignPanels.Hidden(), det.wants[0])
	}
}
