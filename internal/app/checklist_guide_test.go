package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/atlas"
	"poe2filter/internal/campaign"
	"poe2filter/internal/overlay"
)

// kakaoWorld is the campaign box's world with the Korean client's log.
type kakaoWorld struct {
	*campaignWindows
	path   string
	opened []string
}

func (w *kakaoWorld) logPath() string { return w.path }

// kakaoLog writes a KakaoClient.txt as the Korean client keeps it (logs\
// under the game folder) and returns its path and a writer that adds lines.
func kakaoLog(t *testing.T, lines ...string) (string, func(...string)) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "KakaoClient.txt")
	add := func(lines ...string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for _, l := range lines {
			if _, err := f.WriteString(l + "\n"); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(lines...)
	return path, add
}

func newKakaoCampaign(t *testing.T, path string) (*CampaignService, *kakaoWorld, *settingsStore) {
	t.Helper()
	store := testSettings(t)
	w := &kakaoWorld{campaignWindows: &campaignWindows{}, path: path}
	s := newCampaignService(t.TempDir(), campaignDependencies{boxPlacement: w, eventOutput: w, campaignWorld: w, openPage: func(url string) error {
		w.opened = append(w.opened, url)
		return nil
	}}, store, nil)
	return s, w, store
}

// The guide box takes the area the player is in from KakaoClient.txt when
// it is switched on, and follows the log into the next areas: a campaign
// area with its Korean name and notes, an endgame map with its Korean name,
// biomes, boss and the resistances the boss calls for.
func TestCampaignGuideFollowsTheKakaoLog(t *testing.T) {
	path, add := kakaoLog(t,
		"2026/12/10 20:59:00 ***** LOG FILE OPENING *****",
		`2026/12/10 21:00:00 17384312 2caa229f [DEBUG Client 32476] Generating level 1 area "G1_1" with seed 1`,
		`2026/12/10 21:05:00 17384312 2caa229f [DEBUG Client 32476] Generating level 2 area "G1_2" with seed 2`)
	s, _, store := newKakaoCampaign(t, path)
	if v := s.GetCampaignStatus(); v.Area != nil {
		t.Fatalf("an area before the box was on: %+v", v.Area)
	}
	if _, err := store.Update(func(v *overlay.Settings) { v.Enabled, v.CampaignBox = true, true }); err != nil {
		t.Fatal(err)
	}
	v := s.GetCampaignStatus()
	if !v.On || v.Area == nil || v.Area.ID != "G1_2" || v.Area.KO == "" || v.Area.KO == v.Area.Name || len(v.Area.Notes) == 0 || v.ActKO == "" {
		t.Fatalf("Clearfell from the log: %+v", v)
	}
	want, _, _ := campaign.Find("G1_2")
	if v.Area.KO != want.KO {
		t.Fatalf("Korean name %q, want %q", v.Area.KO, want.KO)
	}

	// The game goes on: the log follower tells the box of each new area,
	// as ServiceStartup wires it.
	var w overlay.Whispers
	w.SetOnArea(s.campaignAreaEntered)
	w.Follow(path)
	defer w.Follow("")
	waitFor := func(what string, done func(CampaignStatusView) bool) CampaignStatusView {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			v := s.GetCampaignStatus()
			if done(v) {
				return v
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, v)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	// The follower starts at the log's end; give it a turn before writing.
	time.Sleep(600 * time.Millisecond)
	add(`2026/12/10 21:20:00 17384312 2caa229f [DEBUG Client 32476] Generating level 3 area "G1_3" with seed 3`)
	waitFor("next campaign area", func(v CampaignStatusView) bool { return v.Area != nil && v.Area.ID == "G1_3" })

	add(`2026/12/10 22:40:26 17384312 2caa229f [DEBUG Client 32476] Generating level 79 area "MapWaywardIsle" with seed 817132385`)
	v = waitFor("map", func(v CampaignStatusView) bool { return v.Map != nil })
	m, _ := atlas.Find("MapWaywardIsle")
	if v.Area != nil || v.Map.KO != m.KO || v.Map.KO == "" || len(v.Map.BiomesKO) == 0 || len(v.Map.Bosses) == 0 || v.Map.Bosses[0].KO == "" {
		t.Fatalf("map: %+v", v.Map)
	}
	if r := v.Map.Bosses[0].Resists(); len(r) == 0 {
		t.Fatalf("no resistances for %+v", v.Map.Bosses[0])
	}
	// A hideout says nothing; the box hides there.
	add(`2026/12/10 22:50:00 17384312 2caa229f [DEBUG Client 32476] Generating level 79 area "HideoutFelled" with seed 1`)
	waitFor("hideout", func(v CampaignStatusView) bool { return v.Map == nil && v.Area == nil })
	if campaignKnown("HideoutFelled") {
		t.Fatal("the box would show in a hideout")
	}
}

// The grip's layout button: in an area with pictures it shows or hides
// them ("지형"); in a town, an area without pictures or a map it opens the
// Korean PoE2DB page instead.
func TestCampaignLayoutButtonOpensKoreanPoE2DB(t *testing.T) {
	s, w, store := newKakaoCampaign(t, "")
	if _, err := store.Update(func(v *overlay.Settings) { v.Enabled, v.CampaignBox = true, true }); err != nil {
		t.Fatal(err)
	}
	s.campaignAreaEntered(overlay.Area{ID: "G1_2"})
	for _, on := range []bool{true, false} {
		if got, err := s.ToggleCampaignLayout(); err != nil || got != "pictures" || s.GetCampaignStatus().LayoutOn != on {
			t.Fatalf("toggle to %v: %q %v", on, got, err)
		}
	}
	if len(w.opened) != 0 {
		t.Fatalf("an area with pictures opened %v", w.opened)
	}

	// A campaign area with a page but no pictures, other than a town.
	bare := ""
	for _, act := range campaign.Load().Acts {
		for _, a := range act.Areas {
			if l, ok := campaignLayout(a.ID); ok && len(l.Pictures) == 0 && l.Page != "" && !strings.Contains(strings.ToLower(a.ID), "town") {
				bare = a.ID
			}
		}
	}
	ids := []string{"G1_town", "MapWaywardIsle"}
	if bare != "" {
		ids = append(ids, bare)
	} else {
		t.Log("every campaign area outside towns has pictures")
	}
	for _, id := range ids {
		w.opened = nil
		s.campaignAreaEntered(overlay.Area{ID: id})
		before := store.Get().CampaignLayout
		got, err := s.ToggleCampaignLayout()
		if err != nil || got != "page" || len(w.opened) != 1 || !strings.HasPrefix(w.opened[0], "https://poe2db.tw/kr/") {
			t.Fatalf("%s: %q %v opened %v", id, got, err, w.opened)
		}
		if store.Get().CampaignLayout != before {
			t.Fatalf("%s: the button changed the pictures setting", id)
		}
		if got, err := s.OpenCampaignLayoutPage(); err != nil || got != "page" || len(w.opened) != 2 || w.opened[1] != w.opened[0] {
			t.Fatalf("%s: grip link %q %v %v", id, got, err, w.opened)
		}
	}
}

// Alt+G (the "guide" shortcut) switches the guide box off and on again.
func TestGuideShortcutTogglesTheBox(t *testing.T) {
	s := &AppService{}
	s.settings.path = filepath.Join(t.TempDir(), "overlay.json")
	s.settings.value = overlay.DefaultSettings()
	s.initFeatures()
	if _, err := s.settings.Update(func(v *overlay.Settings) { v.Enabled, v.CampaignBox = true, true }); err != nil {
		t.Fatal(err)
	}
	guide := s.hotkeyActions()["guide"]
	for _, want := range []bool{false, true} {
		guide()
		if s.settings.Get().CampaignBox != want || s.campaignGuide.campaignBoxOn() != want {
			t.Fatalf("after Alt+G: box %v, want %v", s.settings.Get().CampaignBox, want)
		}
	}
	if overlay.DefaultSettings().GuideHotkey != "Alt+G" {
		t.Fatal("the guide shortcut is not Alt+G")
	}
}
