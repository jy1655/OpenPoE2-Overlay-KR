package invscan

import (
	"hash/fnv"
	"image"
	"math"
)

// Reference geometry at 2160 client pixels high. The left margin mirrors
// the inventory's outside margin and the tab strip sits above the grid.
// The pitch comes from the measured inventory. The origin is estimated,
// pending full-client normal/quad screenshots (stash-regex.jpg is cropped).
var stashLayout = struct{ left, top, pitch float64 }{32, 270, 105.3}

func StashGuess(height, side int) Grid {
	scale := float64(height) / 2160
	return Grid{X: stashLayout.left * scale, Y: stashLayout.top * scale, Cell: stashLayout.pitch * scale * 12 / float64(side), Cols: side, Rows: side}
}

// StashArea includes the tab strip used for history and a margin for Align.
func StashArea(height int) image.Rectangle {
	g := StashGuess(height, 12)
	return image.Rect(0, 0, int(g.X+12.5*g.Cell), int(g.Y+12.5*g.Cell))
}

func DetectStash(pic Img, height int) (Grid, bool) {
	for _, side := range []int{24, 12} {
		g := Align(pic, StashGuess(height, side))
		if g.Rect(0, 0).Min.X < 0 || !g.Rect(side-1, side-1).In(image.Rect(0, 0, pic.W, pic.H)) {
			continue
		}
		if stashLines(pic, g, true) && stashLines(pic, g, false) {
			if !Shown(pic, g) {
				return Grid{}, false
			}
			return g, true
		}
	}
	return Grid{}, false
}

// Require repeated thin separators on both axes, including odd quad
// boundaries. Shown alone also accepts solid blue specialty-tab artwork.
func stashLines(pic Img, g Grid, vertical bool) bool {
	light := func(x, y int) float64 {
		i := (y*pic.W + x) * 3
		return float64(pic.Pix[i]+pic.Pix[i+1]+pic.Pix[i+2]) / 3
	}
	good := 0
	for i := 1; i < g.Cols; i++ {
		hits := 0
		for j := 0; j < g.Rows; j++ {
			a, b := float64(i), float64(j)+.5
			if !vertical {
				a, b = b, a
			}
			x, y := int(math.Round(g.X+a*g.Cell)), int(math.Round(g.Y+b*g.Cell))
			dx, dy := 0, 1
			if vertical {
				dx, dy = 1, 0
			}
			k := max(2, int(g.Cell*.09))
			left, right := light(x-dx*k, y-dy*k), light(x+dx*k, y+dy*k)
			for d := -2; d <= 2; d++ {
				v := light(x+d*dx, y+d*dy)
				if v > max(left, right)+6 || v < min(left, right)-6 {
					hits++
					break
				}
			}
		}
		if hits*2 >= g.Rows {
			good++
		}
	}
	return good*5 >= (g.Cols-1)*4
}

// Hash the fixed strip immediately above the estimated grid. Tab captions
// and the active highlight stay put when stacks are moved or resized.
func StashTabHash(pic Img, height int) uint64 {
	g := StashGuess(height, 12)
	r := image.Rect(int(g.X), int(g.Y-.7*g.Cell), int(g.X+12*g.Cell), int(g.Y-.08*g.Cell))
	return stripHash(pic, r)
}

func StashHeading(height int) image.Rectangle {
	g := StashGuess(height, 12)
	return image.Rect(int(g.X+2*g.Cell), 0, int(g.X+10*g.Cell), int(g.Y-.75*g.Cell))
}
func StashHeadingHash(pic Img, height int) uint64 { return stripHash(pic, StashHeading(height)) }

func stripHash(pic Img, r image.Rectangle) uint64 {
	thumb := pic.crop(r).Resize(144, 8)
	h := fnv.New64a()
	for _, v := range thumb.Pix {
		h.Write([]byte{byte(v) / 16})
	}
	return h.Sum64()
}
