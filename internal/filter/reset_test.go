package filter

import "testing"

// Every slider starts at "None" and the strict equipment filter off:
// NeverSink decides until the player picks a rule, tier or level (fresh
// installs, Reset all, Back to defaults, New profile).
func TestDefaultSlidersLeaveItToNeverSink(t *testing.T) {
	c := DefaultConfig()
	c.Normalize()
	for name, v := range map[string]int{
		"unidentified rares": c.T5RareTier, "rare jewels": c.RareJewelTier, "waystones": c.WaystoneTier,
		"uncut gems": c.UncutGemLevel, "uncut support gems": c.UncutSupportLevel,
	} {
		if v != TierOff {
			t.Errorf("%s default %d, want None", name, v)
		}
	}
	if c.QualityThreshold != 0 {
		t.Errorf("quality default %d, want None", c.QualityThreshold)
	}
	if c.IncludeGear {
		t.Error("the strict equipment filter is on by default")
	}
}

// Back to defaults: the filter's rules go, the player's machine settings
// stay, and the result is what a fresh install writes.
func TestResetRulesKeepsTheMachineSettings(t *testing.T) {
	cur := DefaultConfig()
	cur.Normalize()
	cur.MinValue, cur.MinValueUnit, cur.ThresholdOff = 50, "chaos", true
	cur.WaystoneTier, cur.HideGold, cur.Strictness = 15, true, 6
	cur.ItemGroups = append(cur.ItemGroups, ItemGroup{ID: "x", Name: "Mine", Items: []string{"Gold Ring"}})
	cur.HiddenItems = []HiddenItem{{Base: "Iron Ring"}}
	cur.LeagueName, cur.LeagueAuto, cur.FilterName = "Some League", false, "mine"
	cur.Language, cur.SharedScan, cur.ExceptionalScan, cur.ReloadInGame = "tr", false, true, false
	cur.Stacked = StackedBases{"Simulacrum Splinter": true}

	got := ResetRules(cur)
	want := DefaultConfig()
	want.Normalize()
	if got.MinValue != want.MinValue || got.MinValueUnit != want.MinValueUnit || got.ThresholdOff ||
		got.WaystoneTier != want.WaystoneTier || got.HideGold != want.HideGold || got.Strictness != want.Strictness {
		t.Fatalf("rules not reset: %+v", got)
	}
	if len(got.ItemGroups) != len(want.ItemGroups) || len(got.HiddenItems) != 0 {
		t.Fatalf("groups or hidden list not reset: %d groups, %d hidden", len(got.ItemGroups), len(got.HiddenItems))
	}
	if got.LeagueName != "Some League" || got.LeagueAuto || got.FilterName != "mine" || got.Language != "tr" ||
		got.SharedScan || !got.ExceptionalScan || got.ReloadInGame || !got.Stacked["Simulacrum Splinter"] {
		t.Fatalf("machine settings lost: %+v", got)
	}
}
