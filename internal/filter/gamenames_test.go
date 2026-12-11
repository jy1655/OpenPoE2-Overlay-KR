package filter

import (
	"strings"
	"testing"
)

func testNames(t *testing.T) *GameNames {
	t.Helper()
	g, err := ParseGameNames([]byte(`{
        "classes": ["Tower Shields", "Targes", "Crest Shields", "Bucklers", "Boots", "Daggers"],
        "class_changes": {"Shields": ["Tower Shields", "Targes", "Crest Shields"]},
        "base_renames": {"Armoured Cap": "Plumed Cap", "Wyrm Quarterstaff": "Aeonic Quarterstaff"},
        "bases_removed": ["Kinetic Bash"]
    }`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// The table shipped with the app: the 1.0 class split and its renames.
func TestBuiltInGameNames(t *testing.T) {
	g := BuiltInGameNames()
	if len(g.Classes) < 50 {
		t.Fatalf("%d classes, the table looks empty", len(g.Classes))
	}
	if got := strings.Join(g.ClassChanges["Shields"], ", "); got != "Tower Shields, Targes, Crest Shields" {
		t.Errorf("Shields became %q", got)
	}
	known := g.AddClasses(nil)
	for _, c := range []string{"tower shields", "targes", "crest shields", "daggers", "one hand swords", "two hand swords", "traps", "bucklers"} {
		if !known[c] {
			t.Errorf("class %q is missing", c)
		}
	}
	if known["shields"] {
		t.Error("Shields is still listed as a class of the game")
	}
	for old, now := range map[string]string{"Armoured Cap": "Plumed Cap", "Armoured Vest": "Adorned Coat", "Steeltoe Boots": "Studded Boots"} {
		if g.BaseRenames[old] != now {
			t.Errorf("%s became %q, want %q", old, g.BaseRenames[old], now)
		}
	}
	// A new name must be one the game has: never another name that is gone.
	for old, now := range g.BaseRenames {
		if _, gone := g.baseRenames[strings.ToLower(now)]; gone || g.basesRemoved[strings.ToLower(now)] {
			t.Errorf("%s is renamed to %s, which is gone too", old, now)
		}
	}
	for gone, now := range g.ClassChanges {
		for _, c := range now {
			if !known[strings.ToLower(c)] {
				t.Errorf("class %s became %s, which the game does not have", gone, c)
			}
		}
	}
}

func TestAdaptBaseRewritesClassesAndBases(t *testing.T) {
	in := strings.Join([]string{
		"#===== a section =====",
		"Show # exact list",
		"\tClass == \"Boots\" \"Bucklers\" \"Shields\" \"Spears\"",
		"\tBaseType == \"Armoured Cap\" \"Plumed Cap\" \"Wyrm Quarterstaff\"",
		"\tSetFontSize 40",
		"",
		"#Show # switched off",
		"#\tClass == \"Shields\"",
		"#\tSetFontSize 30",
		"",
		"Hide # loose list",
		"\tClass \"Shields\" \"Targes\"",
		"\tBaseType \"Kinetic Bash\" \"Iron\"",
		"",
	}, "\r\n")
	want := strings.Join([]string{
		"#===== a section =====",
		"Show # exact list",
		"\tClass == \"Boots\" \"Bucklers\" \"Tower Shields\" \"Targes\" \"Crest Shields\" \"Spears\"",
		"\tBaseType == \"Plumed Cap\" \"Aeonic Quarterstaff\"",
		"\tSetFontSize 40",
		"",
		"#Show # switched off",
		"#\tClass == \"Tower Shields\" \"Targes\" \"Crest Shields\"",
		"#\tSetFontSize 30",
		"",
		"Hide # loose list",
		"\tClass \"Tower Shields\" \"Targes\" \"Crest Shields\"",
		"\tBaseType \"Iron\"",
		"",
	}, "\r\n")
	g := testNames(t)
	got, res := g.AdaptBase(in)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if strings.Join(res.Changed, "; ") != "BaseType Armoured Cap; BaseType Kinetic Bash; BaseType Wyrm Quarterstaff; Class Shields" || res.Dropped != 0 {
		t.Errorf("result %+v", res)
	}
	// A second pass finds nothing left to do.
	if again, res2 := g.AdaptBase(got); again != got || len(res2.Changed) != 0 {
		t.Errorf("second pass changed the text: %+v", res2)
	}
}

func TestAdaptBaseLeavesOtherTextAlone(t *testing.T) {
	in := "Show # nothing here is old\r\n\tClass == \"Boots\"  \"Bucklers\"\r\n\tBaseType == \"Iron Cap\" \"Iron Cap\"\r\n# Shields are mentioned in prose only\r\n"
	got, res := testNames(t).AdaptBase(in)
	if got != in || len(res.Changed) != 0 || res.Dropped != 0 {
		t.Errorf("text changed: %q %+v", got, res)
	}
}

// A condition that keeps no value: the rule goes, never the condition alone
// (the rule would then match everything); a negated one just drops out.
func TestAdaptBaseDropsARuleLeftWithoutValues(t *testing.T) {
	in := strings.Join([]string{
		"Show # before",
		"\tClass == \"Boots\"",
		"Hide # names only a removed base",
		"\tBaseType == \"Kinetic Bash\"",
		"# a note inside the rule",
		"\tSetFontSize 18",
		"Show # negated",
		"\tBaseType != \"Kinetic Bash\"",
		"\tClass == \"Daggers\"",
		"",
		"#Hide # switched off, left as it is",
		"#\tBaseType == \"Kinetic Bash\"",
	}, "\n")
	want := strings.Join([]string{
		"Show # before",
		"\tClass == \"Boots\"",
		"Show # negated",
		"\tClass == \"Daggers\"",
		"",
		"#Hide # switched off, left as it is",
		"#\tBaseType == \"Kinetic Bash\"",
	}, "\n")
	got, res := testNames(t).AdaptBase(in)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if res.Dropped != 1 {
		t.Errorf("dropped %d rules, want 1", res.Dropped)
	}
}

func TestDropGone(t *testing.T) {
	bases := map[string]string{"armoured cap": "Armoured Cap", "plumed cap": "Plumed Cap", "kinetic bash": "Kinetic Bash", "iron cap": "Iron Cap"}
	if n := testNames(t).DropGone(bases); n != 2 {
		t.Errorf("removed %d names, want 2", n)
	}
	if len(bases) != 2 || bases["plumed cap"] == "" || bases["iron cap"] == "" {
		t.Errorf("left %v", bases)
	}
}

// The base filter may never mention a class a rule of ours names; with the
// game's own class names the self-check keeps it.
func TestSelfCheckKeepsAClassOnlyTheGameLists(t *testing.T) {
	block := "Show\n\tClass == \"Boots\" \"Daggers\" \"Shields\"\n\tSetFontSize 40\n"
	fromBase := map[string]bool{}
	for _, c := range []string{"boots", "gloves", "helmets", "rings", "amulets", "belts", "bows", "wands", "staves", "spears"} {
		fromBase[c] = true
	}
	got, res := SelfCheck(block, testNames(t).AddClasses(fromBase), nil, nil)
	if !strings.Contains(got, `Class == "Boots" "Daggers"`) || strings.Contains(got, "Shields") {
		t.Errorf("got:\n%s", got)
	}
	if strings.Join(res.Unknown, ", ") != "Class Shields" {
		t.Errorf("unknown %v", res.Unknown)
	}
}
