package invscan

import (
	"image"
	"os"
	"strconv"
	"testing"
)

// Set STASH_SHOT to a full-client PNG and STASH_SIDE to 12, 24 or 0
// (unsupported/closed). INVSCAN_ICONS optionally exercises recognition.
func TestLocalStash(t *testing.T) {
	path := os.Getenv("STASH_SHOT")
	if path == "" {
		t.Skip("STASH_SHOT not set")
	}
	side, err := strconv.Atoi(os.Getenv("STASH_SIDE"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	h := img.Bounds().Dy()
	pic := FromImage(img, StashArea(h))
	g, ok := DetectStash(pic, h)
	if ok != (side != 0) || g.Cols != side {
		t.Fatalf("found %+v, want %d", g, side)
	}
	if dir := os.Getenv("INVSCAN_ICONS"); dir != "" && ok {
		m := NewMatcher(loadIcons(t, dir), int(g.Cell+.5))
		t.Logf("grid %+v, filled cells: %d", g, len(m.ReadGridCached(pic, g, &GridCache{})))
	}
}
