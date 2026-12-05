//go:build windows

package overlay

import (
	"image"
	"image/draw"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"

	"poe2filter/internal/wellofsouls"
)

// TestWellOfSoulsScreenshots reads saved screenshots of the Well of Souls
// window the way the price labels' shortcut does: POE2_WELL_SAMPLES=<folder
// of png files> (none is kept in the repository).
func TestWellOfSoulsScreenshots(t *testing.T) {
	dir := os.Getenv("POE2_WELL_SAMPLES")
	if dir == "" {
		t.Skip("POE2_WELL_SAMPLES not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		rgba := image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
		captured := int(float64(w) * runePanelWidths[len(runePanelWidths)-1])
		pixels := make([]byte, 0, captured*h*4)
		for y := 0; y < h; y++ {
			row := rgba.Pix[y*rgba.Stride : y*rgba.Stride+captured*4]
			for i := 0; i < len(row); i += 4 {
				pixels = append(pixels, row[i+2], row[i+1], row[i], 255)
			}
		}
		panels, err := readGamePanels(pixels, captured, w, h, nil)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		t.Logf("%s: well=%v reveal=%v", filepath.Base(path), panels.IsWell, panels.Well.Reveal)
		var texts []string
		for _, o := range panels.Well.Options {
			t.Logf("  %q at %.0f,%.0f %.0fx%.0f", o.Text, o.X, o.Y, o.W, o.H)
			texts = append(texts, o.Text)
		}
		if len(texts) > 0 {
			table, err := wellofsouls.Load(os.DirFS("../../frontend/public/craft"), "data")
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range table.Options(texts, "") {
				t.Logf("  -> %+v", o)
			}
		}
	}
}
