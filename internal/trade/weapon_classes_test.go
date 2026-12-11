package trade

import "testing"

// The weapon classes 1.0 released: one-handed Swords and Daggers take one
// socket (two is exceptional), two-handed Swords and Traps two (three is).
func TestSocketsOfTheWeaponClassesAddedInOnePointZero(t *testing.T) {
	for class, want := range map[string]int{
		"One Hand Swords": 2, "Daggers": 2, "Two Hand Swords": 3, "Traps": 3,
	} {
		if got := ExceptionalSocketMin(class); got != want {
			t.Errorf("ExceptionalSocketMin(%q) = %d, want %d", class, got, want)
		}
	}
	for in, want := range map[string]string{
		"[Trap]": "Traps", "Dagger": "Daggers", "[Sword|One Hand Sword]": "One Hand Swords", "Two Hand Sword": "Two Hand Swords",
	} {
		if got := NormalizeClass(in); got != want {
			t.Errorf("NormalizeClass(%q) = %q, want %q", in, got, want)
		}
	}
	for _, base := range []string{"Shortsword", "Tyrant Blade", "Crescent Dagger", "Mechanised Trap"} {
		if _, ok := BaseLevel(base); !ok {
			t.Errorf("no level for %s", base)
		}
	}
}
