package overlay

import (
	"path/filepath"
	"strings"
	"testing"
)

const alertBoots = `Item Class: Boots
Rarity: Rare
Gale Track
Rough Greaves
--------
Armour: 120 (augmented)
--------
Item Level: 40
--------
{ Prefix Modifier "Stalwart" (Tier: 6) — Life }
+82(40-59) to maximum Life
{ Suffix Modifier "of the Squall" (Tier: 5) — Elemental, Cold, Resistance }
+31(26-30)% to Cold Resistance
{ Suffix Modifier "of the Kiln" (Tier: 6) — Elemental, Fire, Resistance }
+22(21-25)% to Fire Resistance
{ Prefix Modifier "Runner's" (Tier: 4) — Speed }
15% increased Movement Speed
--------
+10% to all Elemental Resistances (rune)
`

func parsedBoots(t *testing.T) Item {
	t.Helper()
	item, err := ParseItem(alertBoots, Catalog{})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestItemAlertStatsAddUpLines(t *testing.T) {
	stats := ItemAlertStats(parsedBoots(t))
	want := map[string]float64{
		"life": 82, "coldRes": 41, "fireRes": 32, "lightningRes": 10, "elementalRes": 83, "totalRes": 83,
		"movementSpeed": 15, "armour": 120, "itemLevel": 40,
	}
	for k, v := range want {
		if stats[k] != v {
			t.Errorf("%s = %v, want %v", k, stats[k], v)
		}
	}
}

func TestAlertRulesMatchClassAndEveryCondition(t *testing.T) {
	boots := parsedBoots(t)
	rules := []AlertRule{
		{ID: "a", Name: "생명력 80 + 저항 60 장화", Enabled: true, Classes: []string{"Boots"}, Conditions: []AlertCondition{{Stat: "life", Min: 80}, {Stat: "elementalRes", Min: 60}}, Sound: "ShExalted"},
		{ID: "b", Name: "too much life", Enabled: true, Classes: []string{"Boots"}, Conditions: []AlertCondition{{Stat: "life", Min: 90}}},
		{ID: "c", Name: "gloves", Enabled: true, Classes: []string{"Gloves"}, Conditions: []AlertCondition{{Stat: "life", Min: 1}}},
		{ID: "d", Name: "off", Enabled: false, Conditions: []AlertCondition{{Stat: "life", Min: 1}}},
		{ID: "e", Name: "no conditions", Enabled: true},
		{ID: "f", Name: "any speed", Enabled: true, Conditions: []AlertCondition{{Stat: "movementSpeed", Min: 10}}},
	}
	got := MatchAlerts(boots, rules)
	if len(got) != 2 || got[0].ID != "a" || got[0].Sound != "ShExalted" || got[1].ID != "f" {
		t.Fatalf("matches = %+v", got)
	}
}

// A Korean client's item is read in English, so the same rule holds; the
// class is compared as the game's English class.
func TestAlertRulesOnKoreanItem(t *testing.T) {
	item := Item{Lang: "ko", Class: "Boots", Rarity: "rare", Mods: []ItemMod{
		{Type: "explicit", Text: "+85 to maximum Life", Display: "생명력 최대치 +85"},
		{Type: "explicit", Text: "+30% to Fire and Cold Resistances", Display: "화염 및 냉기 저항 +30%"},
		{Type: "pseudo", Text: "+85 total maximum Life"},
	}}
	stats := ItemAlertStats(item)
	if stats["life"] != 85 || stats["elementalRes"] != 60 {
		t.Fatalf("stats = %+v", stats)
	}
	rule := AlertPresets()[1]
	if !rule.Match(item, stats) {
		t.Fatalf("preset %+v does not match", rule)
	}
}

func TestAlertRulesNormalizeAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "item_alerts.json")
	rules, err := LoadAlertRules(path)
	if err != nil || len(rules) != 0 {
		t.Fatalf("missing file = %v, %v", rules, err)
	}
	saved, err := SaveAlertRules(path, []AlertRule{
		{Name: "  two   words ", Enabled: true, Classes: []string{" Boots ", "Boots", ""}, Conditions: []AlertCondition{{Stat: "life", Min: 50}, {Stat: "nonsense", Min: 1}}},
		{ID: "same", Name: "x"}, {ID: "same", Name: "y"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved[0].ID == "" || saved[0].Name != "two words" || len(saved[0].Classes) != 1 || len(saved[0].Conditions) != 1 {
		t.Fatalf("normalized = %+v", saved[0])
	}
	if saved[1].ID == saved[2].ID {
		t.Fatal("duplicate ids kept")
	}
	again, err := LoadAlertRules(path)
	if err != nil || len(again) != 3 || again[0].ID != saved[0].ID {
		t.Fatalf("reload = %+v, %v", again, err)
	}
}

// 1.0 split Shields into three classes: a rule saved for Shields goes on
// matching every shield, and the Korean base table names the new classes.
func TestAlertRuleForShieldsCoversTheSplitClasses(t *testing.T) {
	rules := NormalizeAlertRules([]AlertRule{{ID: "a", Enabled: true, Classes: []string{"Boots", "Shields", "Targes"}}})
	if got := strings.Join(rules[0].Classes, ", "); got != "Boots, Tower Shields, Targes, Crest Shields" {
		t.Fatalf("classes: %s", got)
	}
	ko := LocaleByLang("ko")
	classes := map[string]bool{}
	for _, item := range ko.items {
		classes[categoryClasses[item.category]] = true
	}
	for _, class := range []string{"Tower Shields", "Targes", "Crest Shields"} {
		if !classes[class] {
			t.Errorf("no Korean base is of class %s", class)
		}
	}
	if classes["Shields"] {
		t.Error("a Korean base still resolves to the retired class Shields")
	}
}
