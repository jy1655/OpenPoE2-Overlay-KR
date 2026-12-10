package notices

import "slices"

// Feature is a part of the app that wears a "new" dot on its menu entry
// until the player opens it. Since is the version it first shipped in.
type Feature struct {
	ID    string `json:"id"`
	Since string `json:"since"`
}

// Features are the features that can show as new. An id names the menu
// entry that carries the dot (see the frontend's features.svelte.ts).
var Features = []Feature{
	{ID: "panel.economy", Since: "2.27.0"},
	{ID: "panel.regex", Since: "2.27.0"},
	{ID: "settings.patchNotes", Since: "2.27.0"},
	{ID: "settings.buildGuide", Since: "2.27.0"},
	{ID: "settings.feedback", Since: "2.27.0"},
	{ID: "tracker.progress", Since: "2.27.0"},
}

// newMinorLines is how many minor versions a feature stays new for after
// the one it shipped in.
const newMinorLines = 1

// FeatureByID finds a feature of the registry.
func FeatureByID(id string) (Feature, bool) {
	i := slices.IndexFunc(Features, func(f Feature) bool { return f.ID == id })
	if i < 0 {
		return Feature{}, false
	}
	return Features[i], true
}

// NewFeatures returns the ids of the features to mark as new for an app of
// version: not opened yet, and the app not past the minor line after the
// one the feature shipped in (a feature of 2.27.0 is new up to 2.28.x).
func NewFeatures(version string, opened []string) []string {
	out := []string{}
	cur := versionParts(version)
	for _, f := range Features {
		if slices.Contains(opened, f.ID) {
			continue
		}
		since := versionParts(f.Since)
		if cur[0] > since[0] || cur[0] == since[0] && cur[1] > since[1]+newMinorLines {
			continue
		}
		out = append(out, f.ID)
	}
	return out
}
