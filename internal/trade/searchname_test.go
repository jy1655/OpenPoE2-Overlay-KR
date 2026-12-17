package trade

import (
	"testing"

	"poe2filter/internal/edition"
)

// A saved search keeps the name it was saved with; one a patch renamed is
// searched under the current name, on the Kakao site in its list's spelling.
func TestSearchesUseTheCurrentName(t *testing.T) {
	c := NewClient(edition.International(), "Standard", 1)
	c.CurrentName = func(name string) string {
		if name == "Crimson Copper" {
			return "Sanguar Resin"
		}
		return name
	}
	c.KakaoSearchName = func(name string) string {
		if name == "Sanguar Resin" {
			return "진홍 구리"
		}
		return name
	}
	for _, tc := range []struct {
		ed         edition.Edition
		name, want string
	}{
		{edition.International(), "Crimson Copper", "Sanguar Resin"},
		{edition.Kakao(), "Crimson Copper", "진홍 구리"},
		{edition.International(), "Divine Orb", "Divine Orb"},
	} {
		if got := c.searchName(tc.ed, tc.name); got != tc.want {
			t.Errorf("%s %s: %q, want %q", tc.ed.ID(), tc.name, got, tc.want)
		}
	}
}
