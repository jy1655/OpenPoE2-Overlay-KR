package wellofsouls

import (
	"strconv"
	"testing"
)

// The Talisman's three options (see TestTalismanOptions) as the game writes
// them in German, read without the umlaut, come out the same.
func TestInLanguageGerman(t *testing.T) {
	table := craftTable(t)
	in := table.InLanguage([]Wording{
		{Local: "# zu Stärke", English: "# to Strength"},
		{Local: "# zu Intelligenz", English: "# to Intelligence"},
		{Local: "#% erhöhte Totem-Platzierungsgeschwindigkeit", English: "#% increased Totem Placement speed"},
	})
	want := table.Options([]string{"+7 TO STRENGTH", "+6 TO INTELLIGENCE", "31% INCREASED TOTEM PLACEMENT SPEED"}, "")
	got := in.Options([]string{"+7 ZU STARKE", "+6 ZU INTELLIGENZ", "31% ERHÖHTE TOTEM-PLATZIERUNGSGESCHWINDIGKEIT"}, "")
	for i := range want {
		want[i].Text = got[i].Text
		if got[i] != want[i] {
			t.Errorf("option %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if o := in.Options([]string{"+7 TO STRENGTH"}, "")[0]; o.Found {
		t.Errorf("an English line matched in the German table: %+v", o)
	}
}

// A number the language writes out ("per 1 enemy") is no value, and a
// sentence that puts the values in another place still finds its tier.
func TestInLanguageWrittenNumbers(t *testing.T) {
	table := craftTable(t)
	in := table.InLanguage([]Wording{
		{Local: "倒した敵1体ごとに#のライフを獲得する", English: "Gain # Life per enemy killed"},
		{Local: "最大ライフ100ごとに#から#の火棘ダメージ", English: "# to # Fire Thorns damage per 100 maximum Life"},
	})
	want := table.Options([]string{"GAIN 42 LIFE PER ENEMY KILLED"}, "")[0]
	got := in.Options([]string{"倒した敵1体ごとに42のライフを獲得する"}, "")[0]
	if want.TierLo == 0 {
		t.Fatalf("the English line has no tier: %+v", want)
	}
	want.Text = got.Text
	if got != want {
		t.Errorf("life on kill = %+v, want %+v", got, want)
	}
	rows := table.byKey["#to#firethornsdamageper#maximumlife"]
	if len(rows) == 0 {
		t.Skip("no thorns modifier in the tables")
	}
	lo, hi := rows[0].ranges[0][0], rows[0].ranges[1][0]
	english := table.Options([]string{sprint(lo) + " TO " + sprint(hi) + " FIRE THORNS DAMAGE PER 100 MAXIMUM LIFE"}, "")[0]
	local := in.Options([]string{"最大ライフ100ごとに" + sprint(lo) + "から" + sprint(hi) + "の火棘ダメージ"}, "")[0]
	english.Text = local.Text
	if english.TierLo == 0 || local != english {
		t.Errorf("thorns = %+v, want %+v", local, english)
	}
}

// Two modifiers one wording stands for (an item's own stat and the global
// one) are read as either: found, with the tiers of both.
func TestInLanguageSharedWording(t *testing.T) {
	table := craftTable(t)
	in := table.InLanguage([]Wording{
		{Local: "Acumulación de aturdimiento aumentada un #%", English: "#% increased Stun Buildup"},
		{Local: "Acumulación de aturdimiento aumentada un #%", English: "Causes #% increased Stun Buildup"},
	})
	a := table.Options([]string{"10% INCREASED STUN BUILDUP"}, "")[0]
	b := table.Options([]string{"CAUSES 10% INCREASED STUN BUILDUP"}, "")[0]
	got := in.Options([]string{"ACUMULACION DE ATURDIMIENTO AUMENTADA UN 10%"}, "")[0]
	if !a.Found || !b.Found {
		t.Skipf("stun buildup is not in the tables twice: %+v %+v", a, b)
	}
	if !got.Found {
		t.Fatalf("shared wording not found: %+v", got)
	}
	if lo, hi := min(tierOr(a.TierLo, got.TierLo), tierOr(b.TierLo, got.TierLo)), max(a.TierHi, b.TierHi); got.TierLo != lo || got.TierHi != hi {
		t.Errorf("tiers %d..%d, want %d..%d (%+v, %+v)", got.TierLo, got.TierHi, lo, hi, a, b)
	}
}

func tierOr(tier, other int) int {
	if tier == 0 {
		return other
	}
	return tier
}

func sprint(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Digits the recognizer read apart ("1 1 %") are one number.
func TestInLanguageSplitDigits(t *testing.T) {
	table := craftTable(t)
	in := table.InLanguage([]Wording{{Local: "# zu Intelligenz", English: "# to Intelligence"}})
	want := table.Options([]string{"+12 TO INTELLIGENCE"}, "")[0]
	got := in.Options([]string{"+ 1 2 ZU INTELLIGENZ"}, "")[0]
	want.Text = got.Text
	if want.TierLo == 0 || got != want {
		t.Errorf("split digits = %+v, want %+v", got, want)
	}
}

// Of several reads of one modifier, the one that finds a tier wins over a
// read with the number dropped or misread, whichever came first; among
// reads that all find a tier, the one most of them agree on.
func TestPick(t *testing.T) {
	table := craftTable(t)
	good := "+12 TO INTELLIGENCE"
	if got := table.Pick([]string{"+ TO INTELLIGENCE", "+120000 TO INTELLIGENCE", good}); got != good {
		t.Errorf("pick = %q, want the read with a tier", got)
	}
	if got := table.Pick([]string{"+7 TO INTELLIGENCE", good, good}); got != good {
		t.Errorf("pick = %q, want the read two of three agree on", got)
	}
	if got := table.Pick([]string{"NO MODIFIER AT ALL", "+120000 TO INTELLIGENCE"}); got != "+120000 TO INTELLIGENCE" {
		t.Errorf("pick = %q, want the read that at least is a modifier", got)
	}
	if got := table.Pick(nil); got != "" {
		t.Errorf("pick of nothing = %q", got)
	}
}
