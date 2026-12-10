package overlay

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPoBSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(path)
	if s.PoBFolder != "" || s.PoBBuild != "" || !s.Enabled {
		t.Fatal(s)
	}
	s.PoBFolder = "PoB"
	s.PoBBuild = "빌드.xml"
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(path)
	if got.PoBFolder != s.PoBFolder || got.PoBBuild != s.PoBBuild {
		t.Fatal(got)
	}
}
