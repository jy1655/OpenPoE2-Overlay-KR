package invscan

import (
	"image"
	"math"
	"slices"
	"sort"
)

// The Ritual reward window ("Favours") lays its items on a 12×10 grid of
// the inventory's look. Measured by poe2pricer (saxe78/poe2pricer, MIT, see
// NOTICE; Tuning.Favours) at 1440 px height: cells of 70.18 px, the grid's
// top at 356 px in the keyboard UI and 55 px lower in the controller UI.
// Across, the grid is looked for over the whole width.
const (
	RitualCols = 12
	RitualRows = 10

	ritualCell       = 70.18 / 1440
	ritualTop        = 356.0 / 1440
	ritualTopPad     = 411.0 / 1440
	ritualScanStepPx = 3
	// ritualTries is how many places across are checked in full at most.
	ritualTries = 16
)

// RitualTops are the grid's top edges in a client area h pixels high.
func RitualTops(h int) []float64 {
	return []float64{ritualTop * float64(h), ritualTopPad * float64(h)}
}

// DetectRitual finds the Ritual window's grid in a picture of the whole
// client area, h pixels high. Each place across is first checked cheaply
// for the panel's lines down the grid, then aligned and checked in full.
func DetectRitual(pic Img, h int) (Grid, bool) {
	cell := ritualCell * float64(h)
	width := cell * RitualCols
	for _, top := range RitualTops(h) {
		if top+cell*RitualRows > float64(pic.H) {
			continue
		}
		type place struct {
			x float64
			n int
		}
		var places []place
		for x := 0.0; x+width <= float64(pic.W); x += ritualScanStepPx {
			g := Grid{X: x, Y: top, Cell: cell, Cols: RitualCols, Rows: RitualRows}
			if n := lineCount(pic, g, true); n*5 >= (RitualCols-1)*4 {
				places = append(places, place{x, n})
			}
		}
		// The lines repeat every cell, so a place a cell off scores as well;
		// the full check (every cell empty or an item on its ground) tells.
		sort.SliceStable(places, func(a, b int) bool { return places[a].n > places[b].n })
		var tried []float64
		for _, p := range places {
			if len(tried) >= ritualTries {
				break
			}
			if slices.ContainsFunc(tried, func(t float64) bool { return math.Abs(t-p.x) < cell/4 }) {
				continue
			}
			tried = append(tried, p.x)
			g := Align(pic, Grid{X: p.x, Y: top, Cell: cell, Cols: RitualCols, Rows: RitualRows})
			if math.Abs(g.Cell-cell) > cell*0.05 || g.X < 0 || g.Y < 0 || g.X+g.Cell*RitualCols > float64(pic.W) || g.Y+g.Cell*RitualRows > float64(pic.H) {
				continue
			}
			if stashLines(pic, g, true) && stashLines(pic, g, false) && Shown(pic, g) && columnsHeld(pic, g) {
				return g, true
			}
		}
	}
	return Grid{}, false
}

// lineCount is how many of the grid's inner lines (down the grid when
// vertical) show along at least half of it; stashLines' test, counted.
func lineCount(pic Img, g Grid, vertical bool) int {
	light := func(x, y int) float64 {
		x, y = clamp(x, pic.W-1), clamp(y, pic.H-1)
		i := (y*pic.W + x) * 3
		return float64(pic.Pix[i]+pic.Pix[i+1]+pic.Pix[i+2]) / 3
	}
	lines, along := g.Cols, g.Rows
	if !vertical {
		lines, along = g.Rows, g.Cols
	}
	good := 0
	for i := 1; i < lines; i++ {
		hits := 0
		for j := 0; j < along; j++ {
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
		if hits*2 >= along {
			good++
		}
	}
	return good
}

// columnsHeld tells the grid from one a cell off, whose lines fall on the
// same places: in each of its columns and rows most cells are the panel's
// (a dark empty cell, or an item on its blue ground), not the window's
// frame.
func columnsHeld(pic Img, g Grid) bool {
	held := make([]bool, g.Cols*g.Rows)
	for c := 0; c < g.Cols; c++ {
		for r := 0; r < g.Rows; r++ {
			cell := g.Rect(c, r)
			s := max(2, cell.Dx()*12/100)
			tr := image.Rect(cell.Max.X-2*s, cell.Min.Y+s/2, cell.Max.X-s/2, cell.Min.Y+2*s)
			bl := image.Rect(cell.Min.X+s/2, cell.Max.Y-2*s, cell.Min.X+2*s, cell.Max.Y-s/2)
			held[r*g.Cols+c] = darkCell(pic.crop(cell)) || blueGround(pic, tr) || blueGround(pic, bl) || groundShare(pic, cell, ground) >= minGroundShare
		}
	}
	for c := 0; c < g.Cols; c++ {
		n := 0
		for r := 0; r < g.Rows; r++ {
			if held[r*g.Cols+c] {
				n++
			}
		}
		if n*10 < g.Rows*7 {
			return false
		}
	}
	for r := 0; r < g.Rows; r++ {
		n := 0
		for c := 0; c < g.Cols; c++ {
			if held[r*g.Cols+c] {
				n++
			}
		}
		if n*10 < g.Cols*7 {
			return false
		}
	}
	return true
}

// darkCell tells an empty cell of the panel: nearly black inside its lines.
func darkCell(cell Img) bool {
	m := int(float64(min(cell.W, cell.H)) * 0.15)
	var s float64
	n := 0
	for y := m; y < cell.H-m; y++ {
		for x := m; x < cell.W-m; x++ {
			i := (y*cell.W + x) * 3
			s += float64(cell.Pix[i] + cell.Pix[i+1] + cell.Pix[i+2])
			n++
		}
	}
	return n > 0 && s/float64(3*n) < 30
}
