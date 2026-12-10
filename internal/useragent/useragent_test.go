package useragent

import (
	"strings"
	"testing"
)

func TestValueNamesVersionAndContact(t *testing.T) {
	Set("OpenPoE2-Overlay-KR", "2.6.0")
	got := Value()
	if !strings.HasPrefix(got, "OpenPoE2-Overlay-KR/2.6.0 ") || !strings.Contains(got, "contact: "+Contact) {
		t.Fatalf("User-Agent %q", got)
	}
}
