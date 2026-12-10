package invscan

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLocalPanels reads real screenshots, kept off the repository, for the
// panels: set PANELSCAN_SHOTS to a folder of full-screen game screenshots
// named <want>-<anything>.png|jpg, want being none, character, skills, left
// (either), passives, or any (only logged).
func TestLocalPanels(t *testing.T) {
	dir := os.Getenv("PANELSCAN_SHOTS")
	if dir == "" {
		t.Skip("PANELSCAN_SHOTS not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	names := map[Panel]string{PanelNone: "none", PanelLeft: "left", PanelCharacter: "character", PanelSkills: "skills", PanelPassives: "passives"}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		src, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			continue
		}
		b := src.Bounds()
		grab := func(r image.Rectangle) (Img, bool) {
			r = r.Add(b.Min).Intersect(b)
			if r.Empty() {
				return Img{}, false
			}
			return FromImage(src, r), true
		}
		got, ok := ReadPanels(b.Dx(), b.Dy(), grab)
		want, _, _ := strings.Cut(filepath.Base(path), "-")
		line := filepath.Base(path) + ": " + names[got]
		switch {
		case !ok:
			t.Errorf("%s: read failed", line)
		case want == "any":
			t.Log(line)
		case want == names[got], want == "left" && (got == PanelCharacter || got == PanelSkills || got == PanelLeft):
			t.Log(line + " ok")
		default:
			t.Errorf("%s, want %s", line, want)
		}
	}
}
