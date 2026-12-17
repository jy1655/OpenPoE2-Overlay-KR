package filter

import (
	"fmt"
	"strings"
	"testing"

	"poe2filter/internal/prices"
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

// A player's own filter is the base here, not only NeverSink's: a quoted name
// in a trailing comment is not a value, a byte order mark does not hide the
// first rule, and a rule goes on past a blank line.
func TestAdaptBaseReadsAnyFilter(t *testing.T) {
	g := testNames(t)

	out, res := g.AdaptBase("Hide\n    BaseType == \"Armoured Cap\" # was \"Iron Hat\"\n")
	if want := "Hide\n    BaseType == \"Plumed Cap\" # was \"Iron Hat\"\n"; out != want {
		t.Errorf("trailing comment:\n%s\nwant:\n%s", out, want)
	}
	out, res = g.AdaptBase("Hide\n    BaseType == \"Kinetic Bash\" # replaced by \"Iron Hat\"\n\nShow\n    Class == \"Boots\"\n")
	if strings.Contains(out, "BaseType") || !strings.Contains(out, "Class == \"Boots\"") || res.Dropped != 1 {
		t.Errorf("a comment's name became a value (dropped %d):\n%s", res.Dropped, out)
	}

	out, res = g.AdaptBase("\uFEFFHide\n    BaseType == \"Kinetic Bash\"\n\nShow\n    Class == \"Boots\"\n")
	if strings.Contains(out, "Kinetic Bash") || res.Dropped != 1 || !strings.HasPrefix(out, "\uFEFF") {
		t.Errorf("byte order mark (dropped %d):\n%q", res.Dropped, out)
	}

	out, res = g.AdaptBase("Hide\n    BaseType == \"Kinetic Bash\"\n\n    ItemLevel >= 70\n    SetFontSize 18\n\n# Boots\nShow\n    Class == \"Boots\"\n")
	if want := "\n# Boots\nShow\n    Class == \"Boots\"\n"; out != want || res.Dropped != 1 {
		t.Errorf("blank line inside a rule (dropped %d):\n%q\nwant:\n%q", res.Dropped, out, want)
	}
}

// The end of a removed rule: an indented rule header and an Import line start
// something else, and values need no quotes.
func TestAdaptBaseKeepsWhatFollowsARemovedRule(t *testing.T) {
	g := testNames(t)
	out, res := g.AdaptBase("Hide\n    BaseType == \"Kinetic Bash\"\n\n    Show\n        Class == \"Boots\"\n")
	if want := "\n    Show\n        Class == \"Boots\"\n"; out != want || res.Dropped != 1 {
		t.Errorf("indented rule (dropped %d):\n%q\nwant:\n%q", res.Dropped, out, want)
	}
	out, res = g.AdaptBase("Hide\n    BaseType == \"Kinetic Bash\"\n\nImport \"League.filter\"\n")
	if want := "\nImport \"League.filter\"\n"; out != want || res.Dropped != 1 {
		t.Errorf("import (dropped %d):\n%q\nwant:\n%q", res.Dropped, out, want)
	}
	out, res = g.AdaptBase("    Hide\n        BaseType == \"Kinetic Bash\"\nShow\n    Class == \"Boots\"\n")
	if want := "Show\n    Class == \"Boots\"\n"; out != want || res.Dropped != 1 {
		t.Errorf("indented rule removed (dropped %d):\n%q\nwant:\n%q", res.Dropped, out, want)
	}
}

func TestAdaptBaseReadsValuesWithoutQuotes(t *testing.T) {
	g := testNames(t)
	out, res := g.AdaptBase("Show\n    Class == Shields Boots\n")
	if want := "Show\n    Class == \"Tower Shields\" \"Targes\" \"Crest Shields\" Boots\n"; out != want {
		t.Errorf("bare class:\n%q\nwant:\n%q", out, want)
	}
	out, res = g.AdaptBase("Hide\n    BaseType == \"Kinetic Bash\" Emerald # gems\n")
	if want := "Hide\n    BaseType == Emerald # gems\n"; out != want || res.Dropped != 0 {
		t.Errorf("a bare value kept the rule (dropped %d):\n%q\nwant:\n%q", res.Dropped, out, want)
	}
	in := "Show\n    Class == Boots Daggers\n    BaseType Emerald \"Iron Cap\"\n"
	if out, res = g.AdaptBase(in); out != in || len(res.Changed) != 0 {
		t.Errorf("nothing old named, text changed:\n%q", out)
	}
}

// A name the patch took away is left out of the written rules even when the
// known lists are too short for the self check to judge other names by.
func TestSelfCheckDropsRetiredNamesWithShortLists(t *testing.T) {
	block := "Hide\n    BaseType == \"Armoured Cap\"\nShow\n    BaseType == \"Some Base\"\n    Class == \"Shields\" \"Boots\"\n"
	out, res := SelfCheck(block, map[string]bool{"boots": true}, map[string]string{"iron cap": "Iron Cap"}, nil)
	if want := "Show\n    BaseType == \"Some Base\"\n    Class == \"Boots\"\n"; out != want || res.Dropped != 1 {
		t.Errorf("dropped %d, unknown %v:\n%q\nwant:\n%q", res.Dropped, res.Unknown, out, want)
	}
	plain := "Show\n    BaseType == \"Some Base\"\n"
	if out, res = SelfCheck(plain, nil, nil, nil); out != plain || len(res.Unknown) != 0 {
		t.Errorf("nothing retired, text changed: %q %v", out, res.Unknown)
	}
}

// A list saved before a patch renamed a base keeps its entry (the editors,
// undo and the prices go by it); the generator says which name to use now.
func TestSavedListsWithRenamedBasesAreReported(t *testing.T) {
	c := DefaultConfig()
	c.Whitelist = []string{"Armoured Cap", "Iron Cap"}
	c.ChanceBases = []string{" armoured cap "}
	c.ItemGroups = []ItemGroup{{ID: "g", Name: "g", Items: []string{"Steeltoe Boots|x5", "Boots"},
		QuickRules: []QuickRule{{Base: "Armoured Vest", Scope: "all", Action: "hide"}}}}
	c.HiddenItems = []HiddenItem{{Base: "Armoured Cap"}}
	c.Normalize()
	if got := strings.Join(c.Whitelist, ","); got != "Armoured Cap,Iron Cap" {
		t.Errorf("whitelist changed: %s", got)
	}
	if got := strings.TrimSpace(strings.Join(c.ChanceBases, ",")); got != "armoured cap" {
		t.Errorf("chance bases changed: %q", got)
	}
	if len(c.HiddenItems) != 1 || c.HiddenItems[0].Base != "Armoured Cap" {
		t.Errorf("hidden items changed: %+v", c.HiddenItems)
	}
	for _, g := range c.ItemGroups {
		if g.ID == "g" && (strings.Join(g.Items, ",") != "Steeltoe Boots|x5,Boots" || len(g.QuickRules) != 1 || g.QuickRules[0].Base != "Armoured Vest") {
			t.Errorf("group changed: %+v", g)
		}
	}
	got := c.RenamedBases()
	want := [][2]string{{"Armoured Cap", "Plumed Cap"}, {"Steeltoe Boots", "Studded Boots"}, {"Armoured Vest", "Adorned Coat"}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %v, want %v", i, got[i], want[i])
		}
	}
	_, st := GenerateDynamicFilterBlock(c, &prices.Snapshot{}, map[string]string{}, nil)
	n := 0
	for _, w := range st.Warnings {
		if strings.Contains(w, "Plumed Cap") || strings.Contains(w, "Studded Boots") || strings.Contains(w, "Adorned Coat") {
			n++
		}
	}
	if n != 3 {
		t.Errorf("%d rename warnings in %q", n, st.Warnings)
	}
}

// Patch 1.0.0.5 renamed three currencies within a league: a base filter and
// prices from before it must not put the old names into the filter.
func TestBuiltInNamesKnowTheLatestRenames(t *testing.T) {
	g := BuiltInGameNames()
	got, _ := g.AdaptBase("Show\n\tBaseType == \"Crimson Copper\" \"Crimson Iron\" \"Crimson Leather\" \"Crimson Silver\" \"Scarlet Hide\"\n")
	if want := "Show\n\tBaseType == \"Sanguar Resin\" \"Crimson Iron\" \"Sanguar Thread\" \"Sanguar Oil\" \"Scarlet Hide\"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	snap := &prices.Snapshot{Currency: []prices.CurrencyPrice{{Name: "Crimson Silver", ValueEx: 15}, {Name: "Crimson Copper", ValueEx: 4}, {Name: "Sanguar Resin", ValueEx: 5}, {Name: "Crimson Iron", ValueEx: 2}}}
	out := g.AdaptPrices(snap)
	var names []string
	for _, c := range out.Currency {
		names = append(names, fmt.Sprintf("%s %g", c.Name, c.ValueEx))
	}
	if got := strings.Join(names, ", "); got != "Sanguar Oil 15, Sanguar Resin 5, Crimson Iron 2" {
		t.Errorf("prices: %s", got)
	}
	if snap.Currency[0].Name != "Crimson Silver" {
		t.Error("the prices given were changed in place")
	}
	// A file with both names keeps what only the old row knew: the trade id
	// prices are converted with, and the exchange's markets.
	markets := []prices.MarketPrice{{Base: "exalted", ValueEx: 14, Units: 50, Hours: 1}}
	both := &prices.Snapshot{Currency: []prices.CurrencyPrice{{Name: "Crimson Silver", APIID: "crimson-silver", ValueEx: 15, Markets: markets}, {Name: "Sanguar Oil", ValueEx: 16}}}
	if got := g.AdaptPrices(both).Currency; len(got) != 1 || got[0].Name != "Sanguar Oil" || got[0].ValueEx != 16 ||
		got[0].APIID != "crimson-silver" || len(got[0].Markets) != 1 {
		t.Errorf("both names: %+v", got)
	}
	same := &prices.Snapshot{Currency: []prices.CurrencyPrice{{Name: "Divine Orb"}}}
	if g.AdaptPrices(same) != same {
		t.Error("prices without an old name were copied")
	}
}
