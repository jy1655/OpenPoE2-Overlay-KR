package app

import (
	"slices"
	"strings"
	"testing"
)

func TestCommunityLinksOnlyOpenFixedAddresses(t *testing.T) {
	for _, kind := range []string{"", "https://evil.example/", "settings"} {
		if got := communityURL(kind); got != "" {
			t.Errorf("communityURL(%q) = %q, want empty", kind, got)
		}
	}
	links := (&AppService{}).CommunityLinks()
	for _, kind := range links {
		if url := communityURL(kind); !strings.HasPrefix(url, "https://") {
			t.Errorf("%s link %q is not https", kind, url)
		}
	}
	if !slices.Equal(links, []string{"contact"}) {
		t.Errorf("community links = %v, want only contact", links)
	}
	if got := communityURL("contact"); got != "https://github.com/jy1655/OpenPoE2-Overlay-KR/issues" {
		t.Errorf("contact link = %q", got)
	}
}
