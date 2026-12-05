package filter

import (
	"strings"
	"testing"

	"poe2filter/internal/i18n"
	"poe2filter/internal/prices"
)

// With the threshold off no price makes an item valuable or cheap: nothing
// is highlighted or hidden for its worth, and the fixed rules stay.
func TestThresholdOffGoesByNoPrice(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinValue, cfg.MinValueUnit, cfg.FilterMode = 10, "exalted", "hide"
	cfg.ThresholdOff = true
	cfg.T5RareTier = MaxRareTier
	out, st := GenerateDynamicFilterBlock(cfg, testSnapshot(), testBases, nil)

	for _, name := range []string{`"Knight Armour"`, `"Cavalry Boots"`, `"Orb of Alchemy"`} {
		if blockContaining(t, out, "Hide", name) >= 0 {
			t.Errorf("%s hidden for its price with the threshold off", name)
		}
	}
	if blockContaining(t, out, "Show", "Rarity Unique", `"Silk Robe"`) >= 0 {
		t.Error("a unique base highlighted for its price with the threshold off")
	}
	if blockContaining(t, out, "Show", "Sockets >= 2", `"Sekhema Sandals"`, "Corrupted False") >= 0 {
		t.Error("an exceptional base highlighted for its price with the threshold off")
	}
	if !strings.Contains(out, i18n.T("filter.thresholdOff")) {
		t.Error("the header does not say the threshold is off")
	}
	if blockContaining(t, out, "UnidentifiedItemTier >= 5", `"Rings"`) < 0 {
		t.Error("a rule that does not go by price went missing")
	}
	if st.ThresholdEx != 0 || st.ValuableCurrency+st.ValuableUniques+st.ValuableExcept+st.CheapUniques+st.CheapExcept != 0 {
		t.Errorf("stats: %+v", st)
	}
}

// The value groups still go by price with the threshold off, a group under
// the (unused) threshold included, and so do stacks worth a group.
func TestThresholdOffKeepsValueGroups(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MinValue, cfg.MinValueUnit = 1000, "exalted"
	cfg.ThresholdOff = true
	cfg.ItemGroups = []ItemGroup{
		{ID: "g1", Name: "One Divine", Mode: ItemGroupModeValue, ThresholdValue: 1, ThresholdUnit: "divine"},
		{ID: "g2", Name: "Hundred", Mode: ItemGroupModeValue, ThresholdValue: 100, ThresholdUnit: "exalted"},
	}
	snap := testSnapshot()
	snap.Currency = append(snap.Currency, prices.CurrencyPrice{Name: "Simulacrum Splinter", Category: "fragments", ValueEx: 7.36})
	bases := map[string]string{"simulacrum splinter": "Simulacrum Splinter"}
	for k, v := range testBases {
		bases[k] = v
	}
	cfg.Stacked = StackedBases{"Simulacrum Splinter": true}
	out, st := GenerateDynamicFilterBlock(cfg, snap, bases, nil)

	if blockContaining(t, out, "ONE DIVINE", `"Mirror of Kalandra"`) < 0 {
		t.Error("the one divine group lost the Mirror")
	}
	if blockContaining(t, out, "Sockets >= 2", `"Sekhema Sandals"`) < 0 {
		t.Error("the hundred group lost an exceptional base worth 300")
	}
	// 14 splinters reach 100 Exalted; no smaller stack gets a rule, and none
	// is hidden.
	if blockContaining(t, out, "StackSize >= 14", `"Simulacrum Splinter"`) < 0 {
		t.Errorf("a stack worth a value group got no rule\n%s", out)
	}
	if strings.Count(out, `"Simulacrum Splinter"`) != 1 {
		t.Errorf("splinters in more rules than the value group's stack\n%s", out)
	}
	if len(st.Warnings) != 0 {
		t.Errorf("warnings: %v", st.Warnings)
	}
}
