package filter

import (
	"strings"
	"testing"
)

const nsUniqueRules = `# !! Waypoint c11.uniques.low : "Tierlist - Uniques - Low Tier Uniques" : "Uniques"

Show # $type->uniques $tier->t1 !apex_stier
	Rarity Unique
	BaseType == "Runic Fork"
	SetFontSize 45
	SetTextColor 255 0 0 255
	SetBorderColor 255 0 0 255
	SetBackgroundColor 255 255 255 255
	PlayAlertSound 6 300
	PlayEffect Red
	MinimapIcon 0 Red Star

#Show # %D5 $type->uniques $tier->vaaltypeuniques !uniques_b
#	IsVaalUnique True
#	SetFontSize 42

Hide # %H5 $type->uniques $tier->t3 !uniques_b
	Rarity Unique
	BaseType == "Silk Robe"
	SetFontSize 42

Show # $type->uniques $tier->restex !utility_unknownitem
	Rarity Unique
	SetFontSize 45
	SetTextColor 0 255 255 255
	SetBorderColor 0 255 255 255
	SetBackgroundColor 255 0 255 255
	PlayAlertSound 3 300
	PlayEffect Pink
	MinimapIcon 0 Pink Pentagon

Show # $type->rr $tier->restex !gear_hide
	Rarity Rare
	SetFontSize 30
`

func ruleText(t *testing.T, content, tag string) string {
	t.Helper()
	i := strings.Index(content, tag)
	if i < 0 {
		t.Fatalf("no rule %s", tag)
	}
	rule, _, _ := strings.Cut(content[i:], "\n\n")
	return rule
}

func TestRestyleBaseLeavesUnchosenRulesAlone(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Styles = map[string]string{GroupUnique: "neon_green", GroupNSUniqueT1: DefaultThemeID, GroupNSUniqueT2: "ns:gone"}
	cfg.Normalize()
	if got := RestyleBase(nsUniqueRules, cfg, nil); got != nsUniqueRules {
		t.Fatalf("content changed:\n%s", got)
	}
}

func TestRestyleBaseChangesOnlyTheChosenRule(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Styles = map[string]string{GroupNSUniqueUnknown: "ns:uniques_c"}
	cfg.Sounds = map[string]string{GroupNSUniqueUnknown: SoundNone}
	cfg.FontSizes = map[string]int{GroupNSUniqueUnknown: 36}
	cfg.Normalize()
	ns := map[string]Theme{"uniques_c": {Full: true, TextColor: "188 96 37 255", Beam: "Brown", Icon: "Brown", Shape: "Star"}}
	got := RestyleBase(nsUniqueRules, cfg, ns)

	want := "$type->uniques $tier->restex !utility_unknownitem\n\tRarity Unique\n\tSetFontSize 36\n" +
		"\tSetTextColor 188 96 37 255\n\tPlayEffect Brown\n\tMinimapIcon 0 Brown Star"
	if rule := ruleText(t, got, "$type->uniques $tier->restex"); rule != want {
		t.Errorf("rule:\n%s\nwant:\n%s", rule, want)
	}
	before, _, _ := strings.Cut(nsUniqueRules, "Show # $type->uniques $tier->restex")
	if !strings.HasPrefix(got, before) {
		t.Error("rules above the chosen one changed")
	}
	_, after, _ := strings.Cut(nsUniqueRules, "Show # $type->rr")
	if !strings.HasSuffix(got, after) {
		t.Error("the rare rule named restex changed")
	}
}

func TestRestyleBaseKeepsWhatWasNotChosen(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Volumes = map[string]int{GroupNSUniqueT1: 100}
	cfg.Sounds = map[string]string{GroupNSUniqueUnknown: SoundFilePrefix + "mine.mp3"}
	cfg.Styles = map[string]string{GroupNSUniqueLow: "neon_red"}
	cfg.Normalize()
	crlf := strings.ReplaceAll(nsUniqueRules, "\n", "\r\n")
	got := RestyleBase(crlf, cfg, nil)
	if strings.Count(got, "\n") != strings.Count(got, "\r\n") {
		t.Error("line endings mixed")
	}
	got = strings.ReplaceAll(got, "\r\n", "\n")
	t1 := ruleText(t, got, "$type->uniques $tier->t1")
	for _, l := range []string{`BaseType == "Runic Fork"`, "SetTextColor 255 0 0 255", "PlayAlertSound 6 100", "MinimapIcon 0 Red Star"} {
		if !strings.Contains(t1, l) {
			t.Errorf("T1 lost %q:\n%s", l, t1)
		}
	}
	unknown := ruleText(t, got, "$type->uniques $tier->restex")
	if !strings.Contains(unknown, `CustomAlertSound "mine.mp3" 300`) || strings.Contains(unknown, "PlayAlertSound") ||
		!strings.Contains(unknown, "SetBackgroundColor 255 0 255 255") {
		t.Errorf("unknown:\n%s", unknown)
	}
	// A hidden rule and one switched off stay as they are.
	if ruleText(t, got, "$type->uniques $tier->t3") != ruleText(t, nsUniqueRules, "$type->uniques $tier->t3") ||
		ruleText(t, got, "$type->uniques $tier->vaaltype") != ruleText(t, nsUniqueRules, "$type->uniques $tier->vaaltype") {
		t.Error("an inactive rule changed")
	}
}

func TestWithBaseLooks(t *testing.T) {
	content := strings.Replace(nsUniqueRules, "SetBackgroundColor 255 0 255 255\n\tPlayAlertSound 3 300", "SetBackgroundColor 1 2 3 255\n\tPlayAlertSound 9 300", 1)
	by := map[string]StyleGroup{}
	for _, g := range WithBaseLooks(StyleGroups, content) {
		by[g.ID] = g
	}
	if g := by[GroupNSUniqueUnknown]; g.Default.BgColor != "1 2 3 255" || g.DefaultSound != "9" || g.FontSize != 45 || g.Default.Shape != "Pentagon" {
		t.Errorf("unknown: %+v", g)
	}
	if g := by[GroupNSUniqueLow]; g.Default != groupByID[GroupNSUniqueLow].Default {
		t.Errorf("a hidden group should keep the built-in copy: %+v", g)
	}
	if g := by[GroupDivine]; g.Default != groupByID[GroupDivine].Default {
		t.Errorf("divine changed: %+v", g)
	}
}

// A player's own copy of the base filter may have comments and blank lines in
// a rule, comments behind values and indented rules.
const nsEditedRule = `Show # $type->uniques $tier->t1 !apex_stier
	Rarity Unique

	# my own note
	SetFontSize 42 # preferred size
    SetTextColor 255 0 0
	PlayAlertSound 6 300

# the next rule
Show # $type->uniques $tier->restex !utility_unknownitem
	Rarity Unique
	SetFontSize 45
`

func TestRestyleBaseReadsAnEditedFilter(t *testing.T) {
	compact := strings.Replace(nsEditedRule, "\n\n\t# my own note\n", "\n", 1)
	for _, content := range []string{compact, nsEditedRule, "  " + nsEditedRule} {
		cfg := DefaultConfig()
		cfg.Sounds = map[string]string{GroupNSUniqueT1: SoundNone}
		cfg.Normalize()
		want := strings.Replace(content, "\tPlayAlertSound 6 300\n", "", 1)
		if got := RestyleBase(content, cfg, nil); got != want {
			t.Errorf("no sound; got:\n%s\nwant:\n%s", got, want)
		}

		cfg = DefaultConfig()
		cfg.FontSizes = map[string]int{GroupNSUniqueT1: 36}
		cfg.Normalize()
		want = strings.Replace(content, "\tSetFontSize 42 # preferred size\n", "\tSetFontSize 36\n", 1)
		if got := RestyleBase(content, cfg, nil); got != want {
			t.Errorf("font size; got:\n%s\nwant:\n%s", got, want)
		}
	}
}

// A filter saved with a byte order mark may begin with the rule itself.
func TestRestyleBaseFindsTheFirstRuleBehindAMark(t *testing.T) {
	cfg := DefaultConfig()
	cfg.FontSizes = map[string]int{GroupNSUniqueT1: 36}
	cfg.Normalize()
	content := "\uFEFFShow # $type->uniques $tier->t1\n\tRarity Unique\n\tSetFontSize 45\n"
	if got, want := RestyleBase(content, cfg, nil), strings.Replace(content, "45", "36", 1); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, g := range WithBaseLooks([]StyleGroup{{ID: GroupNSUniqueT1, Base: true}}, content) {
		if g.FontSize != 45 {
			t.Errorf("the settings show size %d", g.FontSize)
		}
	}
}
