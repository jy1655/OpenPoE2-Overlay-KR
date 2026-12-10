package iteminfo

import (
	"os"
	"testing"

	"poe2filter/internal/overlay"
)

func testData(t *testing.T) *Data {
	t.Helper()
	return New(os.DirFS("../../frontend/public/craft/data"), ".")
}

func find(t *testing.T, info Info, kind, text string) Mod {
	t.Helper()
	for _, m := range info.Mods {
		if m.Kind == kind && (m.Text == text || m.Name == text || m.NameKo == text) {
			return m
		}
	}
	t.Fatalf("no %s %q in %+v", kind, text, info.Mods)
	return Mod{}
}

// An English advanced copy (Ctrl+Alt+C): tiers from the headers, rolls
// from the ranges beside the numbers.
func TestEnglishHelmetTiersAndRolls(t *testing.T) {
	item := overlay.Item{Class: "Helmets", Rarity: "rare", BaseType: "Kamasan Tiara", ItemLevel: 81, Raw: `Item Class: Helmets
Rarity: Rare
Rapture Salvation
Kamasan Tiara
--------
Energy Shield: 503 (augmented)
--------
Item Level: 81
--------
{ Implicit Modifier }
+12(10-15)% to Cold Resistance (implicit)
--------
{ Prefix Modifier "Pope's" (Tier: 1) — Life, Energy Shield }
41(39-42)% increased Energy Shield
+44(42-49) to maximum Life
{ Suffix Modifier "of the Ice" (Tier: 2) — Elemental, Cold, Resistance }
+39(36-40)% to Cold Resistance
{ Prefix Modifier "Robust" (Tier: 5) — Life }
+84(70-84) to maximum Life`}
	info, err := testData(t).Analyze(item)
	if err != nil {
		t.Fatal(err)
	}
	if info.Page != "Helmets_int" || info.Guessed {
		t.Fatalf("page = %q guessed=%v", info.Page, info.Guessed)
	}
	if info.Prefixes != 2 || info.Suffixes != 1 {
		t.Fatalf("affixes = %d/%d", info.Prefixes, info.Suffixes)
	}
	if info.ClassKo != "투구" {
		t.Fatalf("class ko = %q", info.ClassKo)
	}

	pope := find(t, info, "prefix", "Pope's")
	if !pope.Matched || pope.Tier != 1 || pope.Tiers != 6 || !pope.Top || pope.NextLevel != 0 {
		t.Fatalf("Pope's = %+v", pope)
	}
	if len(pope.Rolls) != 2 || pope.Rolls[0].Pct != 66.7 || pope.Rolls[1].Pct != 28.6 {
		t.Fatalf("Pope's rolls = %+v", pope.Rolls)
	}
	if pope.TextKo != "에너지 보호막 41% 증가\n생명력 최대치 +44" || pope.NameKo != "교황의" {
		t.Fatalf("Pope's ko = %q / %q", pope.TextKo, pope.NameKo)
	}

	ice := find(t, info, "suffix", "of the Ice")
	if ice.Tier != 2 || ice.Rolls[0].Pct != 75 || ice.Pct != 75 {
		t.Fatalf("of the Ice = %+v", ice)
	}
	if ice.NextLevel == 0 || ice.TopLevel != ice.NextLevel {
		t.Fatalf("of the Ice levels = next %d top %d", ice.NextLevel, ice.TopLevel)
	}

	// Robust is T5 of the Life prefixes; at item level 81 T1 is possible.
	robust := find(t, info, "prefix", "Robust")
	if robust.Tier != 5 || robust.BestTier != 1 || robust.Top || robust.Rolls[0].Pct != 100 {
		t.Fatalf("Robust = %+v", robust)
	}
	if robust.NextLevel != 46 {
		t.Fatalf("Robust next level = %d, want 46 (Rotund)", robust.NextLevel)
	}

	implicit := find(t, info, "implicit", "+12(10-15)% to Cold Resistance")
	if implicit.Matched || implicit.Tier != 0 || implicit.Rolls[0].Pct != 40 {
		t.Fatalf("implicit = %+v", implicit)
	}
}

// A Korean client's item reaches the reader in English except its affix
// names; a line the app could not translate stays Korean. Both are matched
// with the Korean texts.
func TestKoreanItemNamesAndUntranslatedLine(t *testing.T) {
	item := overlay.Item{Lang: "ko", Class: "Helmets", Rarity: "rare", BaseType: "Kamasan Tiara", ItemLevel: 70, Raw: `Item Class: Helmets
Rarity: Rare
Kamasan Tiara
--------
Item Level: 70
--------
{ Prefix Modifier "교황의" (Tier: 1) — Life, Energy Shield }
42(39-42)% increased Energy Shield
+42(42-49) to maximum Life
{ Suffix Modifier "- 얼음판" (Tier: 2) — Elemental, Cold, Resistance }
냉기 저항 +38(36-40)%`,
		Mods: []overlay.ItemMod{{Text: "42% increased Energy Shield\n+42 to maximum Life", Display: "에너지 보호막 42% 증가\n생명력 최대치 +42", Type: "explicit"}}}
	info, err := testData(t).Analyze(item)
	if err != nil {
		t.Fatal(err)
	}
	pope := find(t, info, "prefix", "교황의")
	if !pope.Matched || pope.Tier != 1 || pope.Rolls[0].Pct != 100 || pope.Rolls[1].Pct != 0 || pope.Pct != 50 {
		t.Fatalf("교황의 = %+v", pope)
	}
	// Item level 70 is below Pope's 78: T1 rolled before (or the level is
	// read wrong), so the best for the level is a lower tier.
	if pope.BestTier != 2 {
		t.Fatalf("best tier at 70 = %d", pope.BestTier)
	}
	ice := find(t, info, "suffix", "얼음판")
	if !ice.Matched || ice.Tier != 2 || ice.Rolls[0].Pct != 50 {
		t.Fatalf("얼음판 = %+v", ice)
	}
	if ice.TextKo != "냉기 저항 +38%" {
		t.Fatalf("untranslated line ko = %q", ice.TextKo)
	}
	if len(info.Thresholds) == 0 || info.Thresholds[0].Level <= 70 {
		t.Fatalf("thresholds = %+v", info.Thresholds)
	}
}

// Without ranges in the copy (a line typed into the market by hand), the
// roll is read against the matched tier's range.
func TestRollFromTierWhenCopyHasNoRange(t *testing.T) {
	item := overlay.Item{Class: "Boots", Rarity: "magic", BaseType: "Rough Greaves", ItemLevel: 30, Raw: `{ Prefix Modifier "Stalwart" (Tier: 6) — Life }
+50 to maximum Life`}
	info, err := testData(t).Analyze(item)
	if err != nil {
		t.Fatal(err)
	}
	m := find(t, info, "prefix", "Stalwart")
	if len(m.Rolls) != 1 || m.Rolls[0].Min != 40 || m.Rolls[0].Max != 59 || m.Rolls[0].Pct != 52.6 {
		t.Fatalf("Stalwart = %+v", m)
	}
	if m.BestTier != 6 || m.NextLevel != 33 {
		t.Fatalf("Stalwart at 30: best %d next %d", m.BestTier, m.NextLevel)
	}
	if len(info.Thresholds) != 1 || info.Thresholds[0].Level != 33 || info.Thresholds[0].Mods != 1 {
		t.Fatalf("thresholds = %+v", info.Thresholds)
	}
}

func TestUniqueHasRollsWithoutTiers(t *testing.T) {
	item := overlay.Item{Class: "Rings", Rarity: "unique", Name: "Blackheart", BaseType: "Iron Ring", Raw: `{ Unique Modifier }
+28(20-30)% to Chaos Resistance`}
	info, err := testData(t).Analyze(item)
	if err != nil {
		t.Fatal(err)
	}
	if info.Page != "" || len(info.Mods) != 1 || info.Mods[0].Tier != 0 || info.Mods[0].Pct != 80 {
		t.Fatalf("unique = %+v", info)
	}
}

func TestPct(t *testing.T) {
	for _, c := range []struct{ v, lo, hi, want float64 }{
		{85, 80, 89, 55.6}, {80, 80, 89, 0}, {89, 80, 89, 100}, {5, 5, 5, 100}, {95, 80, 89, 100}, {-10, -12, -8, 50},
	} {
		if got := pct(c.v, c.lo, c.hi); got != c.want {
			t.Errorf("pct(%v, %v, %v) = %v, want %v", c.v, c.lo, c.hi, got, c.want)
		}
	}
}
