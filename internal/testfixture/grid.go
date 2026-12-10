// Package testfixture draws synthetic game UI for reader tests.
package testfixture

import (
	"image"
	"image/color"
)

// Grid paints the bright edges and dark ground of empty game cells.
func Grid(img *image.RGBA, cols, rows int, rectAt func(int, int) image.Rectangle) {
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			rect := rectAt(c, r)
			for py := rect.Min.Y; py < rect.Max.Y; py++ {
				for px := rect.Min.X; px < rect.Max.X; px++ {
					v := color.RGBA{8, 8, 10, 255}
					if px == rect.Min.X || py == rect.Min.Y {
						v = color.RGBA{90, 90, 90, 255}
					}
					img.Set(px, py, v)
				}
			}
		}
	}
}

// Icon draws striped item art on a transparent ground.
func Icon(n int, c color.NRGBA, stripe int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	r := float64(n) * 0.42
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx, dy := float64(x)-float64(n)/2, float64(y)-float64(n)/2
			if dx*dx+dy*dy > r*r {
				continue
			}
			p := c
			if (x+y*stripe)%13 < 5 {
				p = color.NRGBA{c.R / 3, c.G / 3, c.B / 3, 255}
			}
			img.SetNRGBA(x, y, p)
		}
	}
	return img
}
