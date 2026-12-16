package invscan

import (
	"image"
	"math"
)

// The inventory's 12×5 grid, measured on a 3840×2160 game (2026-10-18):
// cells of 105.3 px from (2544, 1181). The game sizes its panels by the
// window's height and keeps the inventory at the right edge, so the grid is
// given as shares of the height, its left edge counted from the right.
const (
	InventoryCols = 12
	InventoryRows = 5

	invCell  = 105.3 / 2160
	invLeft  = (3840 - 2544) / 2160.0 // from the right edge
	invTop   = 1181 / 2160.0
	gridSlop = 0.25 // of a cell, searched around the expected place
)

// Grid is where cells lie in a picture: the top-left corner of the first
// cell and the cell's side, both in pixels.
type Grid struct {
	X, Y, Cell float64
	Cols, Rows int
}

// Rect is cell (col, row) in the picture.
func (g Grid) Rect(col, row int) image.Rectangle {
	x, y := g.X+float64(col)*g.Cell, g.Y+float64(row)*g.Cell
	return image.Rect(int(math.Round(x)), int(math.Round(y)), int(math.Round(x+g.Cell)), int(math.Round(y+g.Cell)))
}

// Padded is cell (col, row) with pad pixels more on each side.
func (g Grid) Padded(col, row, pad int) image.Rectangle {
	return g.Rect(col, row).Inset(-pad)
}

// InventoryGuess is where the inventory grid should be in a game client
// area of w×h pixels.
func InventoryGuess(w, h int) Grid {
	H := float64(h)
	return Grid{X: float64(w) - invLeft*H, Y: invTop * H, Cell: invCell * H, Cols: InventoryCols, Rows: InventoryRows}
}

// GoldRect is where the gold figure stands: the box under the grid.
func GoldRect(g Grid) image.Rectangle {
	bottom := g.Y + float64(g.Rows)*g.Cell
	return image.Rect(int(g.X), int(bottom+0.15*g.Cell), int(g.X+5*g.Cell), int(bottom+0.95*g.Cell))
}

// ExpPoint is a point on the experience bar in a game client area of w×h
// pixels: the bar lies along the bottom edge, around the middle.
func ExpPoint(w, h int) image.Point {
	H := float64(h)
	return image.Pt(w/2-int(0.1*H), h-int(0.009*H))
}

// ExpRect is the part of a client area of w×h pixels where the bar's tooltip
// shows: the bottom edge, between the flasks and the skills.
func ExpRect(w, h int) image.Rectangle {
	H := float64(h)
	return image.Rect(w/2-int(0.3*H), h-int(0.065*H), w/2+int(0.75*H), h)
}

// Align finds the grid near guess in pic by the thin lines the panel draws
// between cells, across and down separately: the cell size and offset
// (within a few percent and a quarter cell of the guess) on whose lines
// the picture differs most from what lies to both sides of them. The line
// is brighter than empty cells and darker than items, so the picture is
// taken in strips, each judged on its own.
func Align(pic Img, guess Grid) Grid {
	g := guess
	cellX, x := alignAxis(pic, guess, true)
	cellY, y := alignAxis(pic, guess, false)
	g.X, g.Y = x, y
	// Each axis weighs as the lines it was measured on.
	nx, ny := float64(g.Cols-1), float64(g.Rows-1)
	g.Cell = (cellX*nx + cellY*ny) / (nx + ny)
	return g
}

// lineCap bounds what one strip adds at one place: an item's outline is a
// far stronger edge than the panel's line, but lies elsewhere in each cell.
const lineCap = 40

func alignAxis(pic Img, g Grid, across bool) (cell, start float64) {
	lines, start0 := g.Cols+1, g.X
	n, far0, span := pic.W, g.Y, float64(g.Rows)*g.Cell
	if !across {
		lines, start0 = g.Rows+1, g.Y
		n, far0, span = pic.H, g.X, float64(g.Cols)*g.Cell
	}
	at := func(p, q int) float64 { // p along the axis, q across it
		if !across {
			p, q = q, p
		}
		i := (q*pic.W + p) * 3
		return float64(pic.Pix[i]+pic.Pix[i+1]+pic.Pix[i+2]) / 3
	}
	far := pic.H
	if !across {
		far = pic.W
	}
	// How much each place stands out, the same way, from the places k to
	// either side of it (a line does, the edge of an item or of a cell's
	// ground does not), in strips half a cell thick along the other axis.
	k := max(2, int(g.Cell*0.06+0.5))
	strip := max(4, int(g.Cell/2))
	edge := make([]float64, n)
	prof := make([]float64, n)
	for q0 := clamp(int(far0), far); float64(q0) < far0+span && q0 < far; q0 += strip {
		q1 := min(q0+strip, far, int(far0+span))
		if q1 <= q0 {
			break
		}
		for p := 0; p < n; p++ {
			var s float64
			for q := q0; q < q1; q++ {
				s += at(p, q)
			}
			prof[p] = s / float64(q1-q0)
		}
		for p := k; p < n-k; p++ {
			before, after := prof[p]-prof[p-k], prof[p]-prof[p+k]
			if (before > 0) == (after > 0) {
				edge[p] += math.Min(math.Min(math.Abs(before), math.Abs(after)), lineCap)
			}
		}
	}
	// Peaked around each line, so that the nearer a candidate's lines lie
	// to the real ones, the more it gathers.
	edge = boxBlur(boxBlur(edge, 1), 1)
	best := math.Inf(-1)
	cell, start = g.Cell, start0
	for c := g.Cell * 0.96; c <= g.Cell*1.04; c += 0.05 {
		for s := start0 - gridSlop*g.Cell; s <= start0+gridSlop*g.Cell; s += 0.5 {
			var sum float64
			ok := true
			for i := 0; i < lines; i++ {
				at := s + float64(i)*c
				p := int(math.Floor(at))
				if p < 0 || p+1 >= n {
					ok = false
					break
				}
				// The lines around the grid lie against the panel's
				// frame, which draws them otherwise: only those between
				// cells are counted.
				if i > 0 && i < lines-1 {
					f := at - float64(p)
					sum += edge[p]*(1-f) + edge[p+1]*f
				}
			}
			if ok && sum > best {
				best, cell, start = sum, c, s
			}
		}
	}
	return cell, start
}

func boxBlur(p []float64, r int) []float64 {
	out := make([]float64, len(p))
	for i := range p {
		var s float64
		n := 0
		for j := max(0, i-r); j <= min(len(p)-1, i+r); j++ {
			s += p[j]
			n++
		}
		out[i] = s / float64(n)
	}
	return out
}

// Empty tells an empty cell: the game draws empty ones dark and grey
// (a faint pattern), filled ones on a blue ground with a picture over it.
func Empty(cell Img) bool {
	m := int(float64(min(cell.W, cell.H)) * 0.1)
	var sr, sb, s, ss float64
	n := 0
	for y := m; y < cell.H-m; y++ {
		for x := m; x < cell.W-m; x++ {
			i := (y*cell.W + x) * 3
			r, g, b := float64(cell.Pix[i]), float64(cell.Pix[i+1]), float64(cell.Pix[i+2])
			sr += r
			sb += b
			for _, v := range [3]float64{r, g, b} {
				s += v
				ss += v * v
			}
			n++
		}
	}
	if n == 0 {
		return true
	}
	blue := (sb - sr) / float64(n)
	mean := s / float64(3*n)
	std := math.Sqrt(math.Max(ss/float64(3*n)-mean*mean, 0))
	return blue < 12 && std < 28
}

// Shown tells whether g lies on an item grid at all (the inventory may be
// closed, the game world behind): nearly every cell is either empty or
// holds an item on the game's blue ground, seen in the corners the numbers
// leave free (top right, bottom left) or, under a picture that covers both
// (a jewel's ring), around it; or on the dark red the game gives an item
// not identified yet or one the character cannot use. Empty cells are
// nearly black, as is the screen while the game fades between areas, so
// where two empty cells meet most must show the bright line the panel
// draws between them.
func Shown(pic Img, g Grid) bool {
	ok, n := 0, 0
	empty := make([]bool, g.Rows*g.Cols)
	for r := 0; r < g.Rows; r++ {
		for c := 0; c < g.Cols; c++ {
			cell := g.Rect(c, r)
			n++
			if Empty(pic.crop(cell)) {
				empty[r*g.Cols+c] = true
				ok++
				continue
			}
			s := max(2, cell.Dx()*12/100)
			tr := image.Rect(cell.Max.X-2*s, cell.Min.Y+s/2, cell.Max.X-s/2, cell.Min.Y+2*s)
			bl := image.Rect(cell.Min.X+s/2, cell.Max.Y-2*s, cell.Min.X+2*s, cell.Max.Y-s/2)
			if blueGround(pic, tr) || blueGround(pic, bl) || groundShare(pic, cell, ground) >= minGroundShare ||
				groundShare(pic, cell, redGround) >= minGroundShare {
				ok++
			}
		}
	}
	if n == 0 || ok*10 < n*8 {
		return false
	}
	pairs, lined := 0, 0
	for r := 0; r < g.Rows; r++ {
		for c := 0; c+1 < g.Cols; c++ {
			if empty[r*g.Cols+c] && empty[r*g.Cols+c+1] {
				pairs++
				if gridLine(pic, g, c+1, r) {
					lined++
				}
			}
		}
	}
	return pairs < 2 || lined*10 >= pairs*6
}

// gridLine tells whether the panel's line shows where column c begins in
// row r: some column near it well brighter than the cells either side.
func gridLine(pic Img, g Grid, c, r int) bool {
	x := g.X + float64(c)*g.Cell
	reach := max(3, int(g.Cell*0.12+0.5))
	y0 := clamp(int(g.Y+(float64(r)+0.2)*g.Cell), pic.H)
	y1 := clamp(int(g.Y+(float64(r)+0.8)*g.Cell), pic.H)
	if y1 <= y0 {
		return false
	}
	col := func(px int) float64 {
		px = clamp(px, pic.W-1)
		var s float64
		for y := y0; y < y1; y++ {
			i := (y*pic.W + px) * 3
			s += float64(pic.Pix[i] + pic.Pix[i+1] + pic.Pix[i+2])
		}
		return s / float64(3*(y1-y0))
	}
	var peak float64
	for d := -reach; d <= reach; d++ {
		peak = max(peak, col(int(x+0.5)+d))
	}
	side := (col(int(x-0.3*g.Cell)) + col(int(x+0.3*g.Cell))) / 2
	return peak-side > 15
}

// Bare tells a filled cell whose middle is the plain blue ground: a cell of
// an item bigger than one, its picture drawn over the others, only its
// number (a tablet's uses, a level) in this one's corner. Every item's own
// cell has its picture over the middle (a third of it at the least, seen
// at five sizes); such a cell is none of the listed items.
func Bare(pic Img, cell image.Rectangle) bool {
	w, h := cell.Dx(), cell.Dy()
	r := image.Rect(cell.Min.X+w/4, cell.Min.Y+h/4, cell.Max.X-w/4, cell.Max.Y-h/4).Intersect(image.Rect(0, 0, pic.W, pic.H))
	art, n := 0, 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := (y*pic.W + x) * 3
			n++
			if !ground(pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2]) {
				art++
			}
		}
	}
	return n > 0 && float64(art) < 0.12*float64(n)
}

// ground tells a pixel of the dark blue an item's cell is drawn on.
func ground(red, green, blue float32) bool {
	return blue-red > 8 && max(red, green, blue) < 70 && red < 40
}

// redGround tells a pixel of the dark red under an item not identified yet
// or one the character cannot use (42, 0, 0 as measured). The world's dark
// browns have far more green and blue in them.
func redGround(red, green, blue float32) bool {
	return red > 24 && red < 70 && max(green, blue)*4 < red
}

// minGroundShare is how much of a filled cell shows the blue ground at the
// least: item cells measured 0.12–0.66 (a jewel 0.37–0.45), the game world
// under the grid 0.08 at most but for the odd cell.
const minGroundShare = 0.10

// groundShare is the share of a cell's pixels that are the given ground.
func groundShare(pic Img, cell image.Rectangle, is func(red, green, blue float32) bool) float64 {
	r := cell.Intersect(image.Rect(0, 0, pic.W, pic.H))
	k, n := 0, 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := (y*pic.W + x) * 3
			n++
			if is(pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2]) {
				k++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return float64(k) / float64(n)
}

// blueGround tells the dark blue an item's cell is drawn on.
func blueGround(pic Img, r image.Rectangle) bool {
	p := pic.crop(r)
	var sr, sb float64
	for i := 0; i < p.W*p.H; i++ {
		sr += float64(p.Pix[i*3])
		sb += float64(p.Pix[i*3+2])
	}
	n := float64(max(1, p.W*p.H))
	return sb/n-sr/n > 12 && sb/n > 28
}
