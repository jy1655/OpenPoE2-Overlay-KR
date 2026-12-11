package trade

import "testing"

// Since 1.0 the Shield class is three: Tower Shields, Targes, Crest Shields,
// all with two sockets at most. Trade listings may name the new classes or
// the old one; the filter's socket list names only classes the game has.
func TestShieldClasses(t *testing.T) {
	for _, c := range []string{"Tower Shields", "Targes", "Crest Shields", "Shields"} {
		if got := ExceptionalSocketMin(c); got != 2 {
			t.Errorf("ExceptionalSocketMin(%q) = %d, want 2", c, got)
		}
	}
	for in, want := range map[string]string{
		"[Shield]": "Shields", "Tower Shield": "Tower Shields", "[Targe]": "Targes", "Crest Shield": "Crest Shields",
	} {
		if got := NormalizeClass(in); got != want {
			t.Errorf("NormalizeClass(%q) = %q, want %q", in, got, want)
		}
	}
	for _, c := range SocketClasses(2) {
		if c == "Shields" {
			t.Errorf("SocketClasses(2) names the pre-1.0 class Shields")
		}
	}
}
