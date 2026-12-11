package wellofsouls

import (
	"os"
	"sync"
	"testing"
)

var (
	tableOnce sync.Once
	table     *Table
	tableErr  error
)

// craftTable loads the craft page's own tables, as the app ships them.
func craftTable(t *testing.T) *Table {
	t.Helper()
	tableOnce.Do(func() { table, tableErr = Load(os.DirFS("../../frontend/public/craft"), "data") })
	if tableErr != nil {
		t.Fatal(tableErr)
	}
	return table
}

func TestTemplateAndReading(t *testing.T) {
	key, ranges := template("+(5–8) to Strength")
	if key != "#tostrength" || len(ranges) != 1 || ranges[0] != [2]float64{5, 8} {
		t.Fatalf("template = %q %v", key, ranges)
	}
	key, ranges = template("(6–13)% increased Evasion Rating\n+(7–10) to maximum Life")
	if key != "#increasedevasionrating#tomaximumlife" || len(ranges) != 2 {
		t.Fatalf("hybrid template = %q %v", key, ranges)
	}
	key, ranges = template("+1 to Level of all Spell Skills")
	if key != "#tolevelofallspellskills" || ranges[0] != [2]float64{1, 1} {
		t.Fatalf("fixed template = %q %v", key, ranges)
	}
	key, values := reading("31% INCREASED TOTEM PLACEMENT SPEED")
	if key != "#increasedtotemplacementspeed" || len(values) != 1 || values[0] != 31 {
		t.Fatalf("reading = %q %v", key, values)
	}
}

// The three options of a Talisman read in the game (0.5 league): the totem
// modifier fits only Ulaman's on Talismans and Two Hand Maces, which leaves
// those two kinds for the attributes, the lowest of their eight tiers.
func TestTalismanOptions(t *testing.T) {
	got := craftTable(t).Options([]string{"+7 TO STRENGTH", "+6 TO INTELLIGENCE", "31% INCREASED TOTEM PLACEMENT SPEED"}, "")
	for i, want := range []Option{
		{Found: true, TierLo: 8, TierHi: 8, OfLo: 8, OfHi: 8, Min: 5, Max: 8},
		{Found: true, TierLo: 8, TierHi: 8, OfLo: 8, OfHi: 8, Min: 5, Max: 8},
		{Found: true, Lord: "Ulaman", TierLo: 1, TierHi: 1, OfLo: 1, OfHi: 1, Min: 25, Max: 31},
	} {
		want.Text = got[i].Text
		if got[i] != want {
			t.Errorf("option %d = %+v, want %+v", i, got[i], want)
		}
	}
}

// A wand's options read in the game: a wrapped lord modifier, and a fixed
// +1 whose tiers skip numbers (T8, T6, T4, T3, T1): its worst is T8, not
// the five tiers it has.
func TestWandOptions(t *testing.T) {
	got := craftTable(t).Options([]string{
		"GAIN 42 LIFE PER ENEMY KILLED",
		"ENEMIES HINDERED BY YOU TAKE 6% INCREASED CHAOS\nDAMAGE",
		"+1 TO LEVEL OF ALL LIGHTNING SPELL SKILLS",
	}, "")
	if o := got[0]; o.TierLo != 3 || o.TierHi != 3 || o.OfLo != 8 || o.Min != 41 || o.Max != 53 {
		t.Errorf("life per kill = %+v, want T3 of 8 (41–53)", o)
	}
	if o := got[1]; o.Lord != "Kurgal" || o.Min != 4 || o.Max != 7 {
		t.Errorf("hindered = %+v, want Kurgal 4–7", o)
	}
	// The worst tier is the highest number shown, not the number of tiers
	// (0.5: T8 of tiers T8, T6, T4, T3, T1).
	if o := got[2]; o.TierLo != o.TierHi || o.TierLo != o.OfLo {
		t.Errorf("+1 lightning = %+v, want the worst tier", o)
	}
}

// +110 to maximum Life is a different tier on every kind; the copied item
// settles it, a copied item it cannot roll on is ignored.
func TestLifeNeedsTheItem(t *testing.T) {
	tab := craftTable(t)
	life := []string{"+110 TO MAXIMUM LIFE"}
	if o := tab.Options(life, "")[0]; o.TierLo == o.TierHi {
		t.Fatalf("without the item = %+v, want a span", o)
	}
	if o := tab.Options(life, "Rings")[0]; o.TierLo != o.TierHi || o.Min > 110 || o.Max < 110 {
		t.Fatalf("on a ring = %+v, want the one ring tier holding 110", o)
	}
	if o := tab.Options(life, "Wands")[0]; o.TierLo == o.TierHi {
		t.Fatalf("with a wand that cannot roll life = %+v, want the span", o)
	}
}

func TestMisreadAndUnknown(t *testing.T) {
	tab := craftTable(t)
	if o := tab.Options([]string{"31% INCREASED TOTEM PLACMENT SPEED"}, "Talismans")[0]; o.Lord != "Ulaman" {
		t.Fatalf("one letter misread = %+v", o)
	}
	if o := tab.Options([]string{"NOTHING LIKE A MODIFIER"}, "")[0]; o.Found {
		t.Fatalf("unknown line = %+v", o)
	}
	if o := tab.Options([]string{"+99 TO STRENGTH"}, "Talismans")[0]; !o.Found || o.TierLo != 0 {
		t.Fatalf("value out of every tier = %+v", o)
	}
}
