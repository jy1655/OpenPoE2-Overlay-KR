package invscan

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"math/rand"
	"testing"
)

// nameColour is a colour told by a name: the synthetic tab paints each
// slot's art in its item's colour, and the fake agreer reads it back.
func nameColour(name string) [3]float32 {
	h := fnv.New32a()
	h.Write([]byte(name))
	v := h.Sum32()
	return [3]float32{float32(140 + v%100), float32(140 + v/100%100), float32(140 + v/10000%100)}
}

// paintSlot draws a filled slot as the game does: the blue item ground,
// with bright art in the middle in the item's colour.
func paintSlot(pic Img, r image.Rectangle, name string) {
	art := nameColour(name)
	inner := r.Inset(min(r.Dx(), r.Dy()) / 4)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := [3]float32{14, 14, 55}
			if image.Pt(x, y).In(inner) {
				c = art
			}
			copy(pic.Pix[(y*pic.W+x)*3:], c[:])
		}
	}
}

// colourAgreer agrees with the name whose colour the middle of the cell
// shows.
func colourAgreer(cell Img, side int, names []string) (string, float64) {
	i := (cell.H/2*cell.W + cell.W/2) * 3
	got := [3]float32{cell.Pix[i], cell.Pix[i+1], cell.Pix[i+2]}
	for _, n := range names {
		if nameColour(n) == got {
			return n, 0.95
		}
	}
	return names[0], 0.3
}

func tabAt(t *testing.T, w, h int, kind, placement string) SpecialTab {
	t.Helper()
	for _, c := range SpecialCandidates(w, h) {
		if c.Kind == kind && c.Placement == placement {
			return c
		}
	}
	t.Fatalf("no %s/%s at %dx%d", kind, placement, w, h)
	return SpecialTab{}
}

func TestSpecialTableLoads(t *testing.T) {
	kinds := SpecialKinds()
	if len(kinds) != 13 || kinds[0] != "orbs" {
		t.Fatalf("kinds %v", kinds)
	}
	tab := tabAt(t, 2560, 1440, "orbs", "keyboard")
	first := tab.Slots[0]
	// Orb of Transmutation: centre (84.5, 239.5), 70 px at 1440.
	if first.Name != "Orb of Transmutation" || first.Rect != image.Rect(50, 205, 120, 275) {
		t.Fatalf("first slot %+v", first)
	}
	// Scaled with the height, from the left edge.
	small := tabAt(t, 1920, 1080, "orbs", "keyboard").Slots[0]
	if small.Rect.Dx() < 52 || small.Rect.Dx() > 53 || math.Abs(float64(small.Rect.Min.X)-50*0.75) > 1 {
		t.Fatalf("1080 slot %v", small.Rect)
	}
	// The controller UI stands further right and lower.
	pad := tabAt(t, 2560, 1440, "orbs", "controller").Slots[0]
	if pad.Rect.Min.X-first.Rect.Min.X != 298 || pad.Rect.Min.Y-first.Rect.Min.Y != 55 {
		t.Fatalf("controller slot %v", pad.Rect)
	}
	if a := SpecialArea(2560, 1440); a.Min != (image.Point{}) || a.Max.X < 1100 || a.Max.X > 1300 || a.Max.Y > 1440 {
		t.Fatalf("area %v", a)
	}
	ritual := tabAt(t, 2560, 1440, "ritual", "keyboard")
	alt := false
	for _, s := range ritual.Slots {
		if len(s.Alternatives) == 2 && len(s.Names()) == 2 {
			alt = true
		}
	}
	if !alt {
		t.Fatal("the ritual tab's shared slot lost its alternatives")
	}
}

func TestSlotFilled(t *testing.T) {
	const h = 1440
	pic := solid(200, 200, 8, 8, 10)
	r := image.Rect(20, 20, 90, 90)
	if SlotFilled(pic, r, h) {
		t.Fatal("dark empty slot counted as filled")
	}
	// An empty slot's grey silhouette: bright enough, but no blue ground.
	for y := 40; y < 70; y++ {
		for x := 40; x < 70; x++ {
			copy(pic.Pix[(y*pic.W+x)*3:], []float32{150, 150, 150})
		}
	}
	if SlotFilled(pic, r, h) {
		t.Fatal("silhouette counted as filled")
	}
	paintSlot(pic, r, "Divine Orb")
	if !SlotFilled(pic, r, h) {
		t.Fatal("filled slot missed")
	}
}

func TestReadSpecialTabFindsTheTab(t *testing.T) {
	// Every kind once at 1440; the other placements and sizes on a few.
	type tcase struct {
		size            image.Point
		placement, kind string
	}
	var cases []tcase
	for _, kind := range SpecialKinds() {
		cases = append(cases, tcase{image.Pt(2560, 1440), "keyboard", kind})
	}
	cases = append(cases, tcase{image.Pt(1920, 1080), "controller", "orbs"}, tcase{image.Pt(1920, 1080), "folder", "essence"}, tcase{image.Pt(3440, 1440), "controller", "ritual"}, tcase{image.Pt(3440, 1440), "keyboard", "runes2"})
	for _, tc := range cases {
		size, placement, kind := tc.size, tc.placement, tc.kind
		{
			{
				pic := solid(size.X, size.Y, 8, 8, 10)
				tab := tabAt(t, size.X, size.Y, kind, placement)
				rng := rand.New(rand.NewSource(int64(len(kind))))
				want := map[image.Rectangle]string{}
				for _, s := range tab.Slots {
					if rng.Intn(3) == 0 || len(s.Names()) == 0 {
						continue
					}
					name := s.Names()[len(s.Names())-1]
					paintSlot(pic, s.Rect, name)
					want[s.Rect] = name
				}
				read, ok := ReadSpecialTab(pic, size.X, size.Y, colourAgreer)
				if !ok || read.Kind != kind || read.Placement != placement {
					t.Errorf("%v %s/%s: got %s/%s %v (agreed %d of %d)", size, kind, placement, read.Kind, read.Placement, ok, read.Agreed, read.Checked)
					continue
				}
				if len(read.Slots) != len(want) {
					t.Errorf("%v %s/%s: %d slots read, %d filled", size, kind, placement, len(read.Slots), len(want))
				}
				for _, s := range read.Slots {
					if want[s.Rect] != s.Item || s.Stack != 1 {
						t.Errorf("%v %s/%s: slot %v read %q ×%d, want %q", size, kind, placement, s.Rect, s.Item, s.Stack, want[s.Rect])
					}
				}
			}
		}
	}
}

func TestReadSpecialTabRefusesOtherPictures(t *testing.T) {
	const w, h = 2560, 1440
	// Filled slots whose items disagree with every layout: a normal tab's
	// items under a special layout's places.
	pic := solid(w, h, 8, 8, 10)
	for _, s := range tabAt(t, w, h, "orbs", "keyboard").Slots {
		paintSlot(pic, s.Rect, "Some Ring")
	}
	if read, ok := ReadSpecialTab(pic, w, h, colourAgreer); ok {
		t.Fatalf("read %s from foreign items", read.Kind)
	}
	if _, ok := ReadSpecialTab(solid(w, h, 8, 8, 10), w, h, colourAgreer); ok {
		t.Fatal("read a tab off an empty picture")
	}
}

func TestSpecialAccepted(t *testing.T) {
	for _, c := range []struct {
		checked, agreed int
		ok              bool
	}{{0, 0, false}, {1, 1, true}, {1, 0, false}, {2, 1, false}, {2, 2, true}, {8, 5, true}, {8, 4, false}, {5, 3, true}} {
		if specialAccepted(c.checked, c.agreed) != c.ok {
			t.Errorf("%d of %d: want %v", c.agreed, c.checked, c.ok)
		}
	}
}

func TestDetectRitualGrid(t *testing.T) {
	for _, size := range []image.Point{{2560, 1440}, {1920, 1080}} {
		for _, top := range RitualTops(size.Y) {
			cell := ritualCell * float64(size.Y)
			x := 0.37 * float64(size.X)
			img := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
			// The window's frame around the grid, as bright art.
			for py := 0; py < size.Y; py++ {
				for px := 0; px < size.X; px++ {
					img.Set(px, py, color.RGBA{60, 50, 40, 255})
				}
			}
			g := Grid{X: x, Y: top, Cell: cell, Cols: RitualCols, Rows: RitualRows}
			for r := 0; r < RitualRows; r++ {
				for c := 0; c < RitualCols; c++ {
					rect := g.Rect(c, r)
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
			found, ok := DetectRitual(FromImage(img, img.Bounds()), size.Y)
			if !ok || math.Abs(found.X-x) > 2 || math.Abs(found.Y-top) > 2 || math.Abs(found.Cell-cell) > 0.5 {
				t.Errorf("%v top %.0f: found %+v %v, want x %.1f", size, top, found, ok, x)
			}
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	if _, ok := DetectRitual(FromImage(img, img.Bounds()), 1080); ok {
		t.Error("found a grid on a black picture")
	}
}

func TestMatcherAgrees(t *testing.T) {
	icons := []Icon{
		{Key: "orb", Entries: []Entry{{Name: "Orb of Transmutation"}, {Name: "Greater Orb of Transmutation"}}, Image: blob(64, color.NRGBA{60, 90, 230, 255}, 7)},
		{Key: "green", Entries: []Entry{{Name: "Green"}}, Image: blob(64, color.NRGBA{40, 200, 60, 255}, 3)},
	}
	const cell = 70
	m := NewMatcher(icons, cell)
	pad := Pad(cell)
	c := inCell(icons[0].Image, cell+2*pad, float64(cell)*0.95/float64(cell+2*pad), 2, -1)
	// Tiers share the icon: the place, not the picture, tells them apart.
	if name, s := m.Agrees(c, []string{"Greater Orb of Transmutation"}); name != "Greater Orb of Transmutation" || s < AgreeMin {
		t.Errorf("own icon: %q %.3f", name, s)
	}
	if _, s := m.Agrees(c, []string{"Green"}); s >= AgreeMin {
		t.Errorf("another icon agreed: %.3f", s)
	}
	if name, s := m.Agrees(c, []string{"Not Loaded"}); name != "" || s != -1 {
		t.Errorf("an item without an icon: %q %.3f", name, s)
	}
}
