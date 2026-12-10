package invscan

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestStashScaling(t *testing.T) {
	for _, size := range []image.Point{{1920, 1080}, {2560, 1440}, {3840, 2160}, {3440, 1440}} {
		for _, side := range []int{12, 24} {
			g := StashGuess(size.Y, side)
			pitch := InventoryGuess(size.X, size.Y).Cell * 12 / float64(side)
			if math.Abs(g.Cell-pitch) > 1e-7 || math.Abs(g.X-32*float64(size.Y)/2160) > 1e-7 || math.Abs(g.Y-270*float64(size.Y)/2160) > 1e-7 || g.Rows != side || g.Cols != side || !g.Rect(side-1, side-1).In(image.Rectangle{Max: size}) {
				t.Fatal(size, g)
			}
		}
	}
}

func TestDetectStash(t *testing.T) {
	for _, side := range []int{12, 24, 0} {
		const h = 1080
		img := image.NewRGBA(StashArea(h))
		if side > 0 {
			g := StashGuess(h, side)
			for r := 0; r < side; r++ {
				for c := 0; c < side; c++ {
					rect := g.Rect(c, r)
					for x := rect.Min.X; x < rect.Max.X; x++ {
						img.Set(x, rect.Min.Y, color.White)
					}
					for y := rect.Min.Y; y < rect.Max.Y; y++ {
						img.Set(rect.Min.X, y, color.White)
					}
				}
			}
		} else {
			// A fixed layout with scattered slots.
			for i := 0; i < 8; i++ {
				g := StashGuess(h, 12)
				rect := g.Rect(i, i)
				for x := rect.Min.X; x < rect.Max.X; x++ {
					img.Set(x, rect.Min.Y, color.White)
				}
			}
		}
		g, ok := DetectStash(FromImage(img, img.Bounds()), h)
		if ok != (side != 0) || g.Cols != side {
			t.Errorf("side %d: %+v %v", side, g, ok)
		}
	}
}
