package invscan

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// A synthetic game screen: noisy world, with the marks the panels draw as
// measured on screenshots (panels.go) painted over it.
type screen struct {
	*image.RGBA
	w, h int
}

func newScreen(w, h int, seed int64) screen {
	s := screen{image.NewRGBA(image.Rect(0, 0, w, h)), w, h}
	rng := rand.New(rand.NewSource(seed))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(40 + rng.Intn(80))
			s.SetRGBA(x, y, color.RGBA{v, uint8(int(v) * 9 / 10), uint8(int(v) * 7 / 10), 255})
		}
	}
	return s
}

// fill paints the share-of-height rectangle (as hRect) with c.
func (s screen) fill(anchor byte, x0, y0, x1, y1 float64, c color.RGBA) {
	r := hRect(s.w, s.h, anchor, x0, y0, x1, y1)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			s.SetRGBA(x, y, c)
		}
	}
}

func grey(v uint8) color.RGBA { return color.RGBA{v, v, v, 255} }

var plateGold = color.RGBA{165, 150, 105, 255}

// leftPanel paints a left panel: its ground, title plate, and the frame
// along its right side (frame false: a flat dark frame, as the Challenges
// panel draws).
func (s screen) leftPanel(frame bool) {
	s.fill('l', 0, 0, 0.615, 0.80, color.RGBA{29, 28, 24, 255})
	s.fill('l', 0.19, 0.030, 0.42, 0.078, plateGold)
	if !frame {
		s.fill('l', 0.585, 0.20, 0.615, 0.80, grey(10))
		return
	}
	for _, p := range []struct {
		x0, x1 float64
		v      uint8
	}{
		{0.5835, 0.5875, 3}, {0.5875, 0.5965, 33}, {0.5965, 0.6045, 21},
		{0.6045, 0.6068, 2}, {0.6068, 0.6090, 40}, {0.6090, 0.615, 14},
	} {
		s.fill('l', p.x0, 0.20, p.x1, 0.80, grey(p.v))
	}
}

func (s screen) characterRows() {
	s.fill('l', 0.04, 0.1940, 0.56, 0.1990, grey(52))
	s.fill('l', 0.04, 0.1990, 0.56, 0.2040, grey(8))
}

func (s screen) skillsRows() {
	s.fill('l', 0.04, 0.1415, 0.56, 0.1460, grey(70))
	s.fill('l', 0.04, 0.1460, 0.56, 0.1520, grey(12))
}

func (s screen) passiveTree() {
	s.fill('l', 0, 0, float64(s.w)/float64(s.h), 1, color.RGBA{14, 17, 22, 255})
	s.fill('c', -0.30, 0, 0.30, 0.05, grey(21))
	s.fill('c', -0.115, 0.014, 0.115, 0.041, color.RGBA{182, 160, 106, 255})
	s.fill('r', 0.225, 0.015, 0.01, 0.044, color.RGBA{41, 37, 28, 255})
}

func (s screen) read() (Panel, bool) {
	return ReadPanels(s.w, s.h, func(r image.Rectangle) (Img, bool) {
		r = r.Intersect(s.Bounds())
		if r.Empty() {
			return Img{}, false
		}
		return FromImage(s.RGBA, r), true
	})
}

func TestReadPanels(t *testing.T) {
	sizes := [][2]int{{1920, 1080}, {1366, 768}, {2560, 1440}, {3440, 1440}}
	cases := []struct {
		name  string
		paint func(s screen)
		want  Panel
	}{
		{"world", func(screen) {}, PanelNone},
		{"character", func(s screen) { s.leftPanel(true); s.characterRows() }, PanelCharacter},
		{"skills", func(s screen) { s.leftPanel(true); s.skillsRows() }, PanelSkills},
		{"left panel, rows unread", func(s screen) { s.leftPanel(true) }, PanelLeft},
		{"challenges (flat frame)", func(s screen) { s.leftPanel(false); s.characterRows() }, PanelNone},
		{"frame without the plate", func(s screen) {
			s.leftPanel(true)
			s.characterRows()
			s.fill('l', 0.19, 0.030, 0.42, 0.078, grey(60))
		}, PanelNone},
		{"passive tree", func(s screen) { s.passiveTree() }, PanelPassives},
		{"gold at the top, world around", func(s screen) {
			s.fill('c', -0.115, 0.014, 0.115, 0.041, plateGold)
		}, PanelNone},
		{"passive tree without the points box", func(s screen) {
			s.passiveTree()
			s.fill('r', 0.225, 0.015, 0.01, 0.044, grey(120))
		}, PanelNone},
	}
	for _, size := range sizes {
		for i, c := range cases {
			s := newScreen(size[0], size[1], int64(i))
			c.paint(s)
			got, ok := s.read()
			if !ok || got != c.want {
				t.Errorf("%dx%d %s: got %v (ok %v), want %v", size[0], size[1], c.name, got, ok, c.want)
			}
		}
	}
}

func TestReadPanelsFrameSurvivesATooltip(t *testing.T) {
	s := newScreen(1920, 1080, 7)
	s.leftPanel(true)
	s.characterRows()
	// A tooltip over the frame's upper strip.
	s.fill('l', 0.50, 0.25, 0.70, 0.29, grey(90))
	if got, _ := s.read(); got != PanelCharacter {
		t.Fatalf("got %v", got)
	}
	// Covered over most of its height, the frame is not taken as shown.
	s.fill('l', 0.50, 0.25, 0.70, 0.50, grey(90))
	if got, _ := s.read(); got != PanelNone {
		t.Fatalf("mostly covered: got %v", got)
	}
}

func TestReadPanelsFailedRead(t *testing.T) {
	if _, ok := ReadPanels(1920, 1080, func(image.Rectangle) (Img, bool) { return Img{}, false }); ok {
		t.Fatal("a failed read reported ok")
	}
	if _, ok := ReadPanels(0, 0, nil); ok {
		t.Fatal("an empty client reported ok")
	}
}
