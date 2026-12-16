package invscan

import (
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// TestLocalFrames runs the open check on every picture of INVSCAN_FRAMES (a
// folder) and lists those taken as an open inventory.
func TestLocalFrames(t *testing.T) {
	dir := os.Getenv("INVSCAN_FRAMES")
	if dir == "" {
		t.Skip("INVSCAN_FRAMES not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
	shown := make([]bool, len(files))
	parallel(len(files), func(i int) {
		f, err := os.Open(files[i])
		if err != nil {
			return
		}
		defer f.Close()
		src, _, err := image.Decode(f)
		if err != nil {
			return
		}
		pic := FromImage(src, src.Bounds())
		shown[i] = Shown(pic, Align(pic, InventoryGuess(pic.W, pic.H)))
	})
	n := 0
	for i, s := range shown {
		if s {
			n++
			t.Log(filepath.Base(files[i]))
		}
	}
	t.Logf("%d of %d shown", n, len(files))
}
