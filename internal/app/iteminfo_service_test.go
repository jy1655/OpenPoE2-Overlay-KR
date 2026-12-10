package app

import (
	"os"
	"testing"

	"poe2filter/internal/overlay"
)

// The item info reads the craft tables from the embedded frontend; outside
// a build they sit under craft/data of the public folder, which the
// service finds the same way.
func TestItemInfoFromLastItem(t *testing.T) {
	var snapshot overlay.Snapshot
	s := &ItemInfoService{frontendFS: os.DirFS("../../frontend/public"), dir: t.TempDir(), currentItem: func() *overlay.Item { return snapshot.Item }}
	if _, err := s.ItemInfo(); err == nil {
		t.Fatal("no item read yet, still an answer")
	}
	snapshot = overlay.Snapshot{Mode: "info", Item: &overlay.Item{Class: "Boots", Rarity: "rare", BaseType: "Rough Greaves", ItemLevel: 30,
		Raw: "{ Prefix Modifier \"Stalwart\" (Tier: 6) — Life }\n+50(40-59) to maximum Life"}}
	info, err := s.ItemInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.Page != "Boots_str" || len(info.Mods) != 1 || info.Mods[0].Tier != 6 || info.Mods[0].TextKo != "생명력 최대치 +50" {
		t.Fatalf("info = %+v", info)
	}
}

func TestItemAlertRulesKeptAndMatched(t *testing.T) {
	s := &ItemInfoService{dir: t.TempDir()}
	rules, err := s.GetItemAlerts()
	if err != nil || len(rules) != 0 {
		t.Fatalf("first read = %v, %v", rules, err)
	}
	preset := s.ItemAlertPresets()[0] // boots with movement speed
	preset.Name = "장화 이속"
	if _, err := s.SaveItemAlerts([]overlay.AlertRule{preset}); err != nil {
		t.Fatal(err)
	}
	boots := overlay.Item{Class: "Boots", Mods: []overlay.ItemMod{{Type: "explicit", Text: "20% increased Movement Speed"}}}
	got := s.matchItemAlerts(boots)
	if len(got) != 1 || got[0].Name != "장화 이속" {
		t.Fatalf("matches = %+v", got)
	}
	// A fresh service reads the same rules back from the file.
	again := &ItemInfoService{dir: s.dir}
	if rules, err := again.GetItemAlerts(); err != nil || len(rules) != 1 || rules[0].Name != "장화 이속" {
		t.Fatalf("reload = %+v, %v", rules, err)
	}
}
