package overlay

import (
	"os"
	"path/filepath"
	"testing"
)

// Local collection is on by default, and turning it off must survive a
// save and reload (no omitempty resurrecting the default).
func TestObserveListingsDefaultAndOptOut(t *testing.T) {
	if !DefaultSettings().ObserveListings {
		t.Fatal("local collection should default to on")
	}
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"observe_listings": false, "observe_notice_seen": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(path)
	if s.ObserveListings || !s.ObserveNoticeSeen {
		t.Fatalf("opt-out lost on load: %+v", s.ObserveListings)
	}
}
