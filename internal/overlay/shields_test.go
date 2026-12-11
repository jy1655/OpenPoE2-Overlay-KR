package overlay

import "testing"

// The name tables give every shield one "Shield" category; since 1.0 the
// item class follows the base name.
func TestShieldClassFromBaseName(t *testing.T) {
	for en, want := range map[string]string{
		"Splintered Tower Shield": "Tower Shields",
		"Tawhoan Fortress":        "Tower Shields",
		"Aureate Targe":           "Targes",
		"Venerable Defender":      "Targes",
		"Stoic Crest Shield":      "Crest Shields",
		"Something Else":          "Shields",
	} {
		if got := shieldClass(en); got != want {
			t.Errorf("shieldClass(%q) = %q, want %q", en, got, want)
		}
	}
}
