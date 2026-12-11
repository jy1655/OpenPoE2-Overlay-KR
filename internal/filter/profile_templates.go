package filter

import "strconv"

// ProfileTemplate is a ready-made starting point for a new profile: a base
// filter strictness and a value threshold. A profile made from one is an
// ordinary profile; changing a template later leaves it alone.
type ProfileTemplate struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Strictness is the NeverSink strictness the profile starts on (0..6).
	Strictness int `json:"strictness"`
	// MinValue and MinValueUnit are the value threshold; ThresholdOff starts
	// the profile with the threshold switched off.
	MinValue     float64 `json:"min_value"`
	MinValueUnit string  `json:"min_value_unit"`
	ThresholdOff bool    `json:"threshold_off"`
	// LowLevelExceptional keeps exceptional drops of low-level bases visible.
	LowLevelExceptional bool `json:"low_level_exceptional"`
	// WaystoneTier shows waystones from this tier up and hides the lower ones;
	// 0 leaves waystones to NeverSink, as a new profile does.
	WaystoneTier int `json:"waystone_tier"`
	// Groups are the groups the profile starts with: an empty hide group and
	// an empty show group to fill in, then its value groups.
	Groups []TemplateGroup `json:"groups"`
}

// TemplateGroup is a group of a template. In a value group, drops worth Value
// or more get the theme (a built-in palette, or "ns:" and a NeverSink style)
// and the sound. A show or hide group comes empty, as an example: it writes
// no rule until the player lists items in it.
type TemplateGroup struct {
	Name  string  `json:"name"`
	Mode  string  `json:"mode"` // ItemGroupModeValue, ItemGroupModeShow or ItemGroupModeHide
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
	Theme string  `json:"theme"`
	Sound string  `json:"sound"`
}

// exampleGroups open every template's list.
var exampleGroups = []TemplateGroup{
	{Name: "Hide example", Mode: ItemGroupModeHide},
	{Name: "Show example", Mode: ItemGroupModeShow},
}

// withExamples returns the example groups followed by the value groups.
func withExamples(value []TemplateGroup) []TemplateGroup {
	out := append(make([]TemplateGroup, 0, len(value)+len(exampleGroups)), exampleGroups...)
	for _, g := range value {
		g.Mode = ItemGroupModeValue
		out = append(out, g)
	}
	return out
}

// The value groups of the templates, listed the way the filter writes them:
// the highest first (the list's order does not change the filter, which
// sorts value groups by threshold and puts hide groups ahead of everything).
// The acts and the first maps start at a Chaos Orb; later the endgame starts
// at a Divine Orb and goes on to a hundred.
var (
	campaignGroups = withExamples([]TemplateGroup{
		{Name: "5 Divine", Value: 5, Unit: "divine", Theme: "neon_red", Sound: "8"},
		{Name: "3 Divine", Value: 3, Unit: "divine", Theme: "neon_gold", Sound: "7"},
		{Name: "1 Divine", Value: 1, Unit: "divine", Theme: NeverSinkThemePrefix + "apex_stier", Sound: "6"},
		{Name: "1 Chaos", Value: 1, Unit: "chaos", Theme: NeverSinkThemePrefix + "currency_a", Sound: "1"},
	})
	mappingGroups = withExamples([]TemplateGroup{
		{Name: "100 Divine", Value: 100, Unit: "divine", Theme: "neon_red", Sound: "14"},
		{Name: "10 Divine", Value: 10, Unit: "divine", Theme: NeverSinkThemePrefix + "utility_unknownitem", Sound: "15"},
		{Name: "5 Divine", Value: 5, Unit: "divine", Theme: "neon_gold", Sound: "8"},
		{Name: "3 Divine", Value: 3, Unit: "divine", Theme: NeverSinkThemePrefix + "xeno_a", Sound: "7"},
		{Name: "1 Divine", Value: 1, Unit: "divine", Theme: NeverSinkThemePrefix + "apex_stier", Sound: "6"},
	})
)

// profileTemplates are the built-in templates, in the order they are offered.
// Campaign is for the acts: nothing is hidden for its price while prices are
// still settling. Endgame Start and Endgame Middle are for the first maps,
// Middle leaving the lowest waystones behind; the Mapping ones come after,
// each hiding more.
var profileTemplates = []ProfileTemplate{
	{ID: "campaign", Name: "Campaign", Strictness: 1, MinValue: 10, MinValueUnit: "exalted", ThresholdOff: true, LowLevelExceptional: true, Groups: campaignGroups},
	{ID: "endgame_start", Name: "Endgame Start", Strictness: 1, MinValue: 1, MinValueUnit: "exalted", Groups: campaignGroups},
	{ID: "endgame_middle", Name: "Endgame Middle", Strictness: 2, MinValue: 3, MinValueUnit: "exalted", WaystoneTier: 6, Groups: mappingGroups},
	{ID: "mapping_soft", Name: "Mapping Soft", Strictness: 2, MinValue: 5, MinValueUnit: "exalted", Groups: mappingGroups},
	{ID: "mapping_strict", Name: "Mapping Strict", Strictness: 3, MinValue: 10, MinValueUnit: "exalted", Groups: mappingGroups},
	{ID: "mapping_uber_strict", Name: "Mapping Uber Strict", Strictness: 5, MinValue: 50, MinValueUnit: "exalted", Groups: mappingGroups},
}

// ProfileTemplates returns the built-in templates.
func ProfileTemplates() []ProfileTemplate {
	out := make([]ProfileTemplate, len(profileTemplates))
	for i, t := range profileTemplates {
		t.Groups = append([]TemplateGroup(nil), t.Groups...)
		out[i] = t
	}
	return out
}

// FindProfileTemplate returns the template with that id.
func FindProfileTemplate(id string) (ProfileTemplate, bool) {
	for _, t := range profileTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return ProfileTemplate{}, false
}

// Apply returns the settings of a new profile made from the template: the
// defaults (see ResetRules, which keeps what belongs to the machine and the
// app) with the template's base filter, threshold, waystone tier and groups.
// Cheap items are hidden, never dimmed.
func (t ProfileTemplate) Apply(cur Config) Config {
	c := ResetRules(cur)
	c.Strictness = t.Strictness
	c.MinValue, c.MinValueUnit, c.ThresholdOff = t.MinValue, t.MinValueUnit, t.ThresholdOff
	c.FilterMode = "hide"
	c.ShowLowLevelExceptional = t.LowLevelExceptional
	if t.WaystoneTier > 0 {
		c.WaystoneTier = t.WaystoneTier
	}
	if c.Styles == nil {
		c.Styles = map[string]string{}
	}
	if c.Sounds == nil {
		c.Sounds = map[string]string{}
	}
	c.ItemGroups = nil
	for i, tg := range t.Groups {
		g := ItemGroup{
			ID: "g" + strconv.Itoa(i+1), Name: tg.Name, Mode: tg.Mode,
			ThresholdValue: tg.Value, ThresholdUnit: tg.Unit,
		}
		c.ItemGroups = append(c.ItemGroups, g)
		if tg.Theme != "" {
			c.Styles[g.StyleKey()] = tg.Theme
		}
		if tg.Sound != "" {
			c.Sounds[g.StyleKey()] = tg.Sound
		}
	}
	c.Normalize()
	return c
}
