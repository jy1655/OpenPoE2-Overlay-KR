package app

import "testing"

func TestEdition(t *testing.T) {
	for _, c := range []struct {
		setting        string
		detected, want bool
	}{
		{"auto", true, true}, {"auto", false, false}, {"kakao", false, true}, {"international", true, false},
	} {
		if useKakao(c.setting, c.detected) != c.want {
			t.Error(c)
		}
	}
}
