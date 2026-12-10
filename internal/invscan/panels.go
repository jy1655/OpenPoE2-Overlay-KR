package invscan

import (
	"image"
	"math"
)

// The game's other panels, told from fixed marks of their frames, like the
// inventory's grid (grid.go): the character panel (C) and the skills panel
// (G), which open on the left and share one frame, and the passive tree (P),
// which fills the screen. Places are shares of the client area's height,
// counted from the left edge, the right edge or the middle as the game lays
// them out; colours are brightness (the mean of R, G, B, 0-255) unless said.
//
// Calibration (2026-12-10): measured on players' screenshots, not on the
// Korean client: Steam community and store screenshots of patches 0.3-0.4
// at 1360×768, 1920×1080, 2560×1440, 3440×1440 and 3840×2160 (English,
// Russian and Japanese clients), 4 of the character panel, 2 of the skills
// panel, 6 of the passive tree, 5 of the inventory and 23 without a panel.
// The places agreed within 0.002 of the height. Not measured: the Korean
// client itself, 16:10 and 4:3 screens, the controller UI (laid out
// otherwise; nothing here is found on it), patch 1.0 and later. The tests
// are kept strict so that an unmatched screen leaves the guide shown: a
// panel missed is better than the guide hidden over the game.

// Panel names a panel the reads can find.
type Panel int

const (
	PanelNone      Panel = iota
	PanelLeft            // the character or skills panel's frame, not told which
	PanelCharacter       // the character panel (C)
	PanelSkills          // the skills panel (G)
	PanelPassives        // the passive tree (P), the atlas tree likely too
)

// Grab returns the part r of the game's client area (client coordinates),
// false when it could not be read.
type Grab func(r image.Rectangle) (Img, bool)

// hRect is a rectangle given in shares of the height h: x0, x1 from the left
// edge (anchor 'l'), from the right edge ('r', x0 the farther) or from the
// middle ('c'); y from the top.
func hRect(w, h int, anchor byte, x0, y0, x1, y1 float64) image.Rectangle {
	H := float64(h)
	px := func(x float64) int {
		switch anchor {
		case 'r':
			return w - int(math.Round(x*H))
		case 'c':
			return w/2 + int(math.Round(x*H))
		}
		return int(math.Round(x * H))
	}
	a, b := px(x0), px(x1)
	if a > b {
		a, b = b, a
	}
	return image.Rect(a, int(math.Round(y0*H)), max(b, a+1), max(int(math.Round(y1*H)), int(math.Round(y0*H))+1))
}

// mean is the mean colour of r (in pic's own coordinates).
func (m Img) mean(r image.Rectangle) (red, green, blue float64) {
	r = r.Intersect(image.Rect(0, 0, m.W, m.H))
	n := r.Dx() * r.Dy()
	if n == 0 {
		return 0, 0, 0
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := (y*m.W + x) * 3
			red += float64(m.Pix[i])
			green += float64(m.Pix[i+1])
			blue += float64(m.Pix[i+2])
		}
	}
	f := float64(n)
	return red / f, green / f, blue / f
}

func (m Img) brightness(r image.Rectangle) float64 {
	red, green, blue := m.mean(r)
	return (red + green + blue) / 3
}

// gold tells the gold of a panel's title plate (measured about
// (158-190, 143-171, 99-113)): bright, red and green well over blue.
func gold(red, green, blue float64) bool {
	return red >= 110 && red <= 240 && red-blue >= 35 && green-blue >= 20
}

// The left panels' title plate: a gold plate across x 0.19-0.42, y
// 0.030-0.078; read inside it, around the title.
var leftBanner = [4]float64{0.23, 0.040, 0.38, 0.075}

// The left panels' frame along their right side: from x 0.585 a dark seam
// (brightness about 3), a bright ridge peaking at 0.594 (31-45), a dark gap
// (19-23), a dark seam at 0.606 (about 2), a thin bright line at 0.607-0.608
// (about 40), and the world from 0.615. Read in strips from y 0.25 to 0.75
// (the frame shows from 0.22 to 0.80); the windows below are where each
// part is looked for. The Challenges panel, in the same place with the same
// title plate, has a flat dark frame there and is not taken for these.
const (
	frameX0, frameX1 = 0.575, 0.625 // the part read, from the left
	frameY0, frameY1 = 0.25, 0.75
	frameStrips      = 10
	frameStripsMin   = 8 // a tooltip or the cursor may cover a strip or two
)

var (
	frameSeam1 = [2]float64{0.5830, 0.5870} // darkest: ≤ frameDark
	frameRidge = [2]float64{0.5880, 0.5960} // brightest: ≥ seam1 + frameRise
	frameSeam2 = [2]float64{0.6045, 0.6068}
	frameLine  = [2]float64{0.6068, 0.6095} // brightest: ≥ seam2 + frameRise2
)

const (
	frameDark  = 14
	frameRise  = 14
	frameRise2 = 10
)

// The rows that tell the two left panels apart, averaged across x
// 0.06-0.54: each panel draws a bright line over a near-black row at its own
// height (the character panel at 0.1965/0.2015: 46-61 over 7-9; the skills
// panel at 0.1437/0.1495: 63-82 over 11-14).
var (
	kindX              = [2]float64{0.06, 0.54}
	charLine, charDark = [2]float64{0.1945, 0.1985}, [2]float64{0.1995, 0.2035}
	skillLine, skillDk = [2]float64{0.1420, 0.1455}, [2]float64{0.1475, 0.1515}
)

// The passive tree's marks: the gold title plate at the top middle (x -0.10
// to 0.10 from the middle, y 0.015-0.044), the dark ornate frame left of it,
// the skill points box at the top right (x 0.01-0.225 from the right, about
// (37-46, 33-41, 25-32)), and the tree's blue-black ground at either side
// (brightness 11-23). The bottom of the screen is no help: unlike the
// controller UI, the tree leaves the life and mana orbs and the skill bar
// shown.
var (
	treeTitle  = [4]float64{-0.10, 0.015, 0.10, 0.044}
	treeFrame  = [4]float64{-0.26, 0.005, -0.13, 0.045}
	treePoints = [4]float64{0.205, 0.018, 0.03, 0.041} // from the right
	treeLeft   = [4]float64{0.02, 0.40, 0.20, 0.60}
	treeRight  = [4]float64{0.45, 0.40, 0.25, 0.60} // from the right
)

// ReadPanels tells which of the panels it knows is open in a game client
// area of w×h pixels, reading it through grab: the passive tree, else a left
// panel (PanelCharacter, PanelSkills, or PanelLeft when the frame is found
// but not which panel it is). Small parts are read first and the rest only
// when they match. ok is false when a read failed.
func ReadPanels(w, h int, grab Grab) (p Panel, ok bool) {
	if w <= 0 || h <= 0 {
		return PanelNone, false
	}
	tree, ok := passiveTree(w, h, grab)
	if !ok {
		return PanelNone, false
	}
	if tree {
		return PanelPassives, true
	}
	return leftPanel(w, h, grab)
}

// grabMean reads r and returns its mean colour.
func grabMean(grab Grab, r image.Rectangle) (red, green, blue float64, ok bool) {
	pic, ok := grab(r)
	if !ok {
		return 0, 0, 0, false
	}
	red, green, blue = pic.mean(image.Rect(0, 0, pic.W, pic.H))
	return red, green, blue, true
}

func passiveTree(w, h int, grab Grab) (open, ok bool) {
	r, g, b, ok := grabMean(grab, hRect(w, h, 'c', treeTitle[0], treeTitle[1], treeTitle[2], treeTitle[3]))
	if !ok || !gold(r, g, b) {
		return false, ok
	}
	if r, g, b, ok = grabMean(grab, hRect(w, h, 'c', treeFrame[0], treeFrame[1], treeFrame[2], treeFrame[3])); !ok || (r+g+b)/3 > 40 {
		return false, ok
	}
	r, g, b, ok = grabMean(grab, hRect(w, h, 'r', treePoints[0], treePoints[1], treePoints[2], treePoints[3]))
	if !ok {
		return false, false
	}
	if v := (r + g + b) / 3; v < 22 || v > 75 || b > r+4 {
		return false, true
	}
	dark := 0
	for _, side := range []image.Rectangle{
		hRect(w, h, 'l', treeLeft[0], treeLeft[1], treeLeft[2], treeLeft[3]),
		hRect(w, h, 'r', treeRight[0], treeRight[1], treeRight[2], treeRight[3]),
	} {
		r, g, b, ok := grabMean(grab, side)
		if !ok {
			return false, false
		}
		if (r+g+b)/3 <= 38 && b+4 >= r {
			dark++
		}
	}
	return dark >= 1, true
}

func leftPanel(w, h int, grab Grab) (Panel, bool) {
	r, g, b, ok := grabMean(grab, hRect(w, h, 'l', leftBanner[0], leftBanner[1], leftBanner[2], leftBanner[3]))
	if !ok || !gold(r, g, b) {
		return PanelNone, ok
	}
	area := hRect(w, h, 'l', frameX0, frameY0, frameX1, frameY1)
	pic, ok := grab(area)
	if !ok {
		return PanelNone, false
	}
	if !LeftFrame(pic, float64(h), area.Min) {
		return PanelNone, true
	}
	rows := hRect(w, h, 'l', kindX[0], skillLine[0]-0.004, kindX[1], charDark[1]+0.004)
	pic, ok = grab(rows)
	if !ok {
		return PanelLeft, true
	}
	return panelKind(pic, float64(h), rows.Min), true
}

// LeftFrame tells whether pic, read at origin (client pixels) in a client
// area of height H, shows the left panels' frame along their right side.
func LeftFrame(pic Img, H float64, origin image.Point) bool {
	// Each column's brightness in each strip.
	y0, y1 := int(frameY0*H)-origin.Y, int(frameY1*H)-origin.Y
	y0, y1 = max(y0, 0), min(y1, pic.H)
	if y1-y0 < frameStrips || pic.W == 0 {
		return false
	}
	at := func(x float64) int { return int(math.Round(x*H)) - origin.X }
	best := 0
	// The whole pattern may lie a pixel or two off the measured places.
	slop := max(1, int(0.002*H+0.5))
	for off := -slop; off <= slop; off++ {
		good := 0
		for s := 0; s < frameStrips; s++ {
			sy0 := y0 + (y1-y0)*s/frameStrips
			sy1 := y0 + (y1-y0)*(s+1)/frameStrips
			col := func(x int) float64 {
				x = min(max(x+off, 0), pic.W-1)
				return pic.brightness(image.Rect(x, sy0, x+1, sy1))
			}
			lo := func(win [2]float64) float64 {
				v := math.Inf(1)
				for x := at(win[0]); x <= max(at(win[1]), at(win[0])); x++ {
					v = math.Min(v, col(x))
				}
				return v
			}
			hi := func(win [2]float64) float64 {
				v := math.Inf(-1)
				for x := at(win[0]); x <= max(at(win[1]), at(win[0])); x++ {
					v = math.Max(v, col(x))
				}
				return v
			}
			s1, rd, s2, ln := lo(frameSeam1), hi(frameRidge), lo(frameSeam2), hi(frameLine)
			if s1 <= frameDark && s2 <= frameDark && rd-s1 >= frameRise && ln-s2 >= frameRise2 {
				good++
			}
		}
		best = max(best, good)
	}
	return best >= frameStripsMin
}

// panelKind tells the character panel from the skills panel by the rows
// read in pic at origin; PanelLeft when neither shows.
func panelKind(pic Img, H float64, origin image.Point) Panel {
	x0, x1 := int(kindX[0]*H)-origin.X, int(kindX[1]*H)-origin.X
	row := func(band [2]float64, off int) float64 {
		a := int(math.Round(band[0]*H)) - origin.Y + off
		b := max(int(math.Round(band[1]*H))-origin.Y+off, a+1)
		return pic.brightness(image.Rect(x0, a, x1, b))
	}
	slop := max(1, int(0.002*H+0.5))
	for off := -slop; off <= slop; off++ {
		if line, dark := row(charLine, off), row(charDark, off); dark <= 16 && line >= 30 && line-dark >= 22 {
			return PanelCharacter
		}
		if line, dark := row(skillLine, off), row(skillDk, off); dark <= 20 && line >= 48 && line-dark >= 30 {
			return PanelSkills
		}
	}
	return PanelLeft
}
