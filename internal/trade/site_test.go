package trade

import "testing"

func TestSiteURL(t *testing.T) {
	www := "https://www.pathofexile.com/trade2/search/poe2/Standard/abc"
	kr := "https://kr.pathofexile.com/trade2/search/poe2/Standard/abc"
	cases := []struct {
		in     string
		korean bool
		want   string
	}{
		{www, true, kr},
		{kr, true, kr},
		{kr, false, www},
		{www, false, www},
		{www + "/live", true, kr + "/live"},
		{"https://evil.example/trade2/search/poe2/x", true, "https://evil.example/trade2/search/poe2/x"},
	}
	for _, c := range cases {
		if got := SiteURL(c.in, c.korean); got != c.want {
			t.Errorf("SiteURL(%q, %v) = %q, want %q", c.in, c.korean, got, c.want)
		}
	}
	if !IsSearchURL(www) || !IsSearchURL(kr) {
		t.Error("IsSearchURL rejects a trade host")
	}
	for _, bad := range []string{"https://kr.pathofexile.com.evil.example/trade2/search/poe2/x", "https://www.pathofexile.com/forum", "http://kr.pathofexile.com/trade2/search/poe2/x"} {
		if IsSearchURL(bad) {
			t.Errorf("IsSearchURL(%q) = true", bad)
		}
	}
}
