package app

import "testing"

func TestPreferKoreanTrade(t *testing.T) {
	cases := []struct {
		ui, game string
		want     bool
	}{
		{"ko", "", true},
		{"en", "ko", true},
		{"en", "", false},
		{"auto", "ja", false},
	}
	for _, c := range cases {
		if got := preferKoreanTrade(c.ui, c.game); got != c.want {
			t.Errorf("preferKoreanTrade(%q, %q) = %v", c.ui, c.game, got)
		}
	}
}
