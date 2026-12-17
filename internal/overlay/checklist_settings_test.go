package overlay

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"poe2filter/internal/edition"
)

// A first start has no settings file: the edition is "auto", which prices on
// the Kakao trade site until the game's log says otherwise.
func TestFreshInstallStartsOnAutomaticEditionPreferringKakao(t *testing.T) {
	s := LoadSettings(filepath.Join(t.TempDir(), "overlay.json"))
	if s.GameEdition != "auto" {
		t.Fatalf("edition %q, want auto", s.GameEdition)
	}
	if got := edition.Resolve(s.GameEdition, "").ID(); got != "kakao" {
		t.Fatalf("auto before any log resolves to %q, want kakao", got)
	}
}

// The inventory scan offers off and manual only, and the switches that read
// the screen without a key press (stash on opening, hiding the guide when a
// game panel opens) are gone: a file from a build that had them comes back
// without them once saved.
func TestRemovedAutomaticSwitchesStayGone(t *testing.T) {
	if !slices.Equal(InventoryScanModes, []string{ScanOff, ScanManual}) {
		t.Fatalf("scan modes %v, want off and manual", InventoryScanModes)
	}
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true,"inventory_scan":"auto","stash_auto":true,"campaign_over_panels":false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(path)
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"stash_auto"`, `"campaign_over_panels"`} {
		if strings.Contains(string(raw), key) {
			t.Errorf("saved settings still hold %s", key)
		}
	}
	if got := LoadSettings(path).InventoryScan; got != ScanManual {
		t.Errorf("inventory scan %q after saving, want manual", got)
	}
}
