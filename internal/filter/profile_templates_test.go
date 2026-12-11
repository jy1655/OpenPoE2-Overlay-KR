package filter

import "testing"

func TestProfileTemplates(t *testing.T) {
	want := []struct {
		id         string
		name       string
		strictness int
		value      float64
		off        bool
		waystone   int
	}{
		{"campaign", "Campaign", 1, 10, true, 0},
		{"endgame_start", "Endgame Start", 1, 1, false, 0},
		{"endgame_middle", "Endgame Middle", 2, 3, false, 6},
		{"mapping_soft", "Mapping Soft", 2, 5, false, 0},
		{"mapping_strict", "Mapping Strict", 3, 10, false, 0},
		{"mapping_uber_strict", "Mapping Uber Strict", 5, 50, false, 0},
	}
	got := ProfileTemplates()
	if len(got) != len(want) {
		t.Fatalf("templates = %d, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.id || g.Name != w.name || g.Strictness != w.strictness || g.MinValue != w.value || g.ThresholdOff != w.off || g.WaystoneTier != w.waystone {
			t.Errorf("template %d = %+v, want %+v", i, g, w)
		}
		if g.MinValueUnit != "exalted" {
			t.Errorf("%s: unit = %q, want exalted", g.ID, g.MinValueUnit)
		}
	}
	// The returned slice is a copy.
	got[0].Name = "changed"
	if ProfileTemplates()[0].Name != "Campaign" {
		t.Error("ProfileTemplates must return a copy")
	}
}

func TestProfileTemplateApply(t *testing.T) {
	cur := DefaultConfig()
	cur.FilterName = "mine"
	cur.LeagueName, cur.LeagueAuto = "Some League", false
	cur.Language = "tr"
	cur.FilterMode = "dim"
	cur.MinValue, cur.MinValueUnit = 3, "divine"
	cur.Whitelist = append(cur.Whitelist, "Chaos Orb")
	cur.WaystoneTier = 12
	cur.Normalize()

	for _, tpl := range ProfileTemplates() {
		c := tpl.Apply(cur)
		if c.Strictness != tpl.Strictness {
			t.Errorf("%s: strictness = %d, want %d", tpl.ID, c.Strictness, tpl.Strictness)
		}
		if c.MinValue != tpl.MinValue || c.MinValueUnit != tpl.MinValueUnit || c.ThresholdOff != tpl.ThresholdOff {
			t.Errorf("%s: threshold = %v %s off=%v", tpl.ID, c.MinValue, c.MinValueUnit, c.ThresholdOff)
		}
		if c.FilterMode != "hide" {
			t.Errorf("%s: filter mode = %q, want hide", tpl.ID, c.FilterMode)
		}
		if c.ShowLowLevelExceptional != tpl.LowLevelExceptional {
			t.Errorf("%s: low-level exceptional = %v", tpl.ID, c.ShowLowLevelExceptional)
		}
		// A template without a waystone tier leaves waystones to NeverSink,
		// whatever the current profile had.
		wantWaystone := TierOff
		if tpl.WaystoneTier > 0 {
			wantWaystone = tpl.WaystoneTier
		}
		if c.WaystoneTier != wantWaystone {
			t.Errorf("%s: waystone tier = %d, want %d", tpl.ID, c.WaystoneTier, wantWaystone)
		}
		// The rest is the defaults, and what belongs to the app stays.
		if len(c.Whitelist) != len(DefaultConfig().Whitelist) {
			t.Errorf("%s: filter settings were not reset", tpl.ID)
		}
		if c.FilterName != "mine" || c.LeagueName != "Some League" || c.LeagueAuto || c.Language != "tr" {
			t.Errorf("%s: app settings changed: %q %q %v %q", tpl.ID, c.FilterName, c.LeagueName, c.LeagueAuto, c.Language)
		}
	}
}

func TestProfileTemplateGroups(t *testing.T) {
	type want struct {
		name  string
		value float64
		unit  string
		theme string
		sound string
	}
	campaign := []want{
		{"5 Divine", 5, "divine", "neon_red", "8"},
		{"3 Divine", 3, "divine", "neon_gold", "7"},
		{"1 Divine", 1, "divine", "ns:apex_stier", "6"},
		{"1 Chaos", 1, "chaos", "ns:currency_a", "1"},
	}
	mapping := []want{
		{"100 Divine", 100, "divine", "neon_red", "14"},
		{"10 Divine", 10, "divine", "ns:utility_unknownitem", "15"},
		{"5 Divine", 5, "divine", "neon_gold", "8"},
		{"3 Divine", 3, "divine", "ns:xeno_a", "7"},
		{"1 Divine", 1, "divine", "ns:apex_stier", "6"},
	}
	// A profile that already has groups of its own: none of them survive.
	cur := DefaultConfig()
	cur.ItemGroups = []ItemGroup{{ID: "g1", Name: "mine", Items: []string{"Chaos Orb"}}, {ID: "g9", Name: "other"}}
	cur.Styles = map[string]string{"user:g1": "neon_green", "user:g9": "dark"}
	cur.Sounds = map[string]string{"user:g9": "3"}
	cur.Normalize()

	for _, tpl := range ProfileTemplates() {
		wants := mapping
		if tpl.ID == "campaign" || tpl.ID == "endgame_start" {
			wants = campaign
		}
		c := tpl.Apply(cur)
		// An empty hide group and an empty show group, then the value groups
		// from the highest down.
		if len(c.ItemGroups) != len(wants)+2 {
			t.Fatalf("%s: %d groups, want %d", tpl.ID, len(c.ItemGroups), len(wants)+2)
		}
		hide, show := c.ItemGroups[0], c.ItemGroups[1]
		if show.Name != "Show example" || show.GroupMode() != ItemGroupModeShow || show.Always || len(show.Items) != 0 {
			t.Errorf("%s: show example = %+v", tpl.ID, show)
		}
		if hide.Name != "Hide example" || hide.GroupMode() != ItemGroupModeHide || !hide.Hide || len(hide.Items) != 0 {
			t.Errorf("%s: hide example = %+v", tpl.ID, hide)
		}
		for _, g := range []ItemGroup{show, hide} {
			if _, ok := c.Styles[g.StyleKey()]; ok {
				t.Errorf("%s %s: an example group must keep the default look", tpl.ID, g.Name)
			}
			if _, ok := c.Sounds[g.StyleKey()]; ok {
				t.Errorf("%s %s: an example group must keep the default sound", tpl.ID, g.Name)
			}
		}
		for i, w := range wants {
			g := c.ItemGroups[i+2]
			if g.Name != w.name || g.GroupMode() != ItemGroupModeValue || g.ThresholdValue != w.value || g.ThresholdUnit != w.unit || len(g.Items) != 0 {
				t.Errorf("%s group %d = %+v, want %+v", tpl.ID, i, g, w)
			}
			if got := c.Styles[g.StyleKey()]; got != w.theme {
				t.Errorf("%s %s: theme = %q, want %q", tpl.ID, w.name, got, w.theme)
			}
			if got := c.Sounds[g.StyleKey()]; got != w.sound {
				t.Errorf("%s %s: sound = %q, want %q", tpl.ID, w.name, got, w.sound)
			}
		}
		if _, left := c.Styles["user:g9"]; left {
			t.Errorf("%s: the old group's style was kept", tpl.ID)
		}
	}
}

// Endgame Middle leaves the lowest waystones behind: T6 and up are shown,
// everything below is hidden right after. The others write no waystone rule.
func TestProfileTemplateWaystones(t *testing.T) {
	for _, tpl := range ProfileTemplates() {
		out, _ := GenerateDynamicFilterBlock(tpl.Apply(DefaultConfig()), testSnapshot(), testBases, nil)
		show := blockContaining(t, out, "Show", `Class == "Waystones"`, "WaystoneTier >= 6")
		hide := blockContaining(t, out, "Hide", `Class == "Waystones"`)
		if tpl.ID != "endgame_middle" {
			if show >= 0 || hide >= 0 {
				t.Errorf("%s: wrote a waystone rule (show %d, hide %d)", tpl.ID, show, hide)
			}
			continue
		}
		if show < 0 || hide != show+1 {
			t.Errorf("%s: want a show rule from T6 and the hide rule right after it (show %d, hide %d)", tpl.ID, show, hide)
		}
	}
}

func TestFindProfileTemplate(t *testing.T) {
	if tpl, ok := FindProfileTemplate("mapping_soft"); !ok || tpl.MinValue != 5 {
		t.Errorf("mapping_soft = %+v, %v", tpl, ok)
	}
	if _, ok := FindProfileTemplate("nope"); ok {
		t.Error("unknown template found")
	}
}
