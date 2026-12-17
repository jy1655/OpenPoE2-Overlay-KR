package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"poe2filter/internal/overlay"
)

// A PoB folder without PoB fails the comparison alone, with the error the
// comparison box turns into its "PoB not found" reason (PoBComparison.svelte
// failureKey). The price check is a separate call.
func TestWrongPoBFolderFailsOnlyTheComparison(t *testing.T) {
	dir := t.TempDir()
	build := filepath.Join(dir, "빌드.xml")
	if err := os.WriteFile(build, []byte(`<PathOfBuilding2/>`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{filepath.Join(dir, "not-pob"), "relative-pob"} {
		s := &PoBService{settings: &settingsStore{value: overlay.Settings{PoBFolder: folder, PoBBuild: build}}}
		result, err := s.CompareWithBuild("Item Class: Rings\nRarity: Rare\nProbe Band\nIron Ring", build, "", "ko", "")
		if err == nil || result != nil || !strings.Contains(err.Error(), "installation missing") {
			t.Errorf("%s: result %v, error %v; want the missing-installation error", folder, result, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "not-pob")); !os.IsNotExist(err) {
		t.Error("the comparison created the PoB folder")
	}
}
