//go:build windows

package overlay

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestLocalGrab saves the game's client area, read off the screen as the
// app reads it, to OVERLAY_GRAB (a PNG). With OVERLAY_GRAB_WATCH (seconds)
// it keeps looking while the game is in front and saves a numbered picture
// each time the right half of the screen changes much (a panel opening),
// six at the most.
func TestLocalGrab(t *testing.T) {
	out := os.Getenv("OVERLAY_GRAB")
	if out == "" {
		t.Skip("OVERLAY_GRAB not set")
	}
	save := func(img *image.RGBA, path string) {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	secs, _ := strconv.Atoi(os.Getenv("OVERLAY_GRAB_WATCH"))
	if secs <= 0 {
		img, area, err := CaptureGameClient()
		if err != nil {
			t.Fatal(err)
		}
		save(img, out)
		t.Logf("client %v, game in front %v", area, IsGameWindow(ForegroundWindow()))
		return
	}
	var last *image.RGBA
	saved := 0
	for end := time.Now().Add(time.Duration(secs) * time.Second); time.Now().Before(end) && saved < 6; time.Sleep(700 * time.Millisecond) {
		if !IsGameWindow(ForegroundWindow()) {
			continue
		}
		img, _, err := CaptureGameClient()
		if err != nil {
			continue
		}
		if last != nil && last.Bounds() == img.Bounds() && rightHalfChange(last, img) < 14 {
			continue
		}
		if last != nil {
			saved++
			path := filepath.Join(filepath.Dir(out), fmt.Sprintf("watch-%d.png", saved))
			save(img, path)
			t.Logf("%s at %s", path, time.Now().Format("15:04:05"))
		}
		last = img
	}
}

// rightHalfChange is the mean difference per channel between the right
// halves of two pictures of one size.
func rightHalfChange(a, b *image.RGBA) float64 {
	r := a.Bounds()
	var sum, n float64
	for y := r.Min.Y; y < r.Max.Y; y += 3 {
		for x := (r.Min.X + r.Max.X) / 2; x < r.Max.X; x += 3 {
			i := a.PixOffset(x, y)
			for k := 0; k < 3; k++ {
				d := float64(a.Pix[i+k]) - float64(b.Pix[i+k])
				if d < 0 {
					d = -d
				}
				sum += d
				n++
			}
		}
	}
	return sum / n
}
