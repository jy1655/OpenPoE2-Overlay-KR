package app

import (
	"image"
	"poe2filter/internal/invscan"
	"testing"
)

func TestSaleCell(t *testing.T) {
	for _, side := range []int{12, 24} {
		g := invscan.Grid{X: 20, Y: 30, Cell: 240 / float64(side), Cols: side, Rows: side}
		size := int(g.Cell)
		for _, tc := range []struct {
			x, y int
			want image.Rectangle
		}{
			{1, 1, image.Rect(20, 30, 20+size, 30+size)},
			{2, 3, image.Rect(20+size, 30+2*size, 20+2*size, 30+3*size)},
			{side, side, image.Rect(260-size, 270-size, 260, 270)},
		} {
			for _, hint := range []int{0, side} {
				if rect, ok := saleCell(g, hint, tc.x, tc.y); !ok || rect != tc.want {
					t.Fatalf("%d %d,%d = %v %t", side, tc.x, tc.y, rect, ok)
				}
			}
		}
		for _, tc := range [][3]int{{0, 0, 1}, {0, 1, 0}, {0, side + 1, 1}, {0, 1, side + 1}, {36 - side, 1, 1}} {
			if _, ok := saleCell(g, tc[0], tc[1], tc[2]); ok {
				t.Errorf("%d accepted %v", side, tc)
			}
		}
	}
}
