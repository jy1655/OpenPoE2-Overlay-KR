package invscan

import (
	"image"
	"strconv"
	"testing"
)

// The filled-slot test holds at 1080, 1440 and 2160: an empty slot's grey
// silhouette is not an item, the blue ground with art is.
func TestSlotFilledAtEveryHeight(t *testing.T) {
	for _, h := range []int{1080, 1440, 2160} {
		w := h * 16 / 9
		tab := tabAt(t, w, h, "orbs", "keyboard")
		pic := solid(w, h, 8, 8, 10)
		empty, filled := tab.Slots[0].Rect, tab.Slots[1].Rect
		in := empty.Inset(empty.Dx() / 4)
		for y := in.Min.Y; y < in.Max.Y; y++ {
			for x := in.Min.X; x < in.Max.X; x++ {
				copy(pic.Pix[(y*pic.W+x)*3:], []float32{150, 150, 150})
			}
		}
		paintSlot(pic, filled, "Divine Orb")
		if SlotFilled(pic, empty, h) || !SlotFilled(pic, filled, h) {
			t.Errorf("%d: silhouette %v, item %v", h, SlotFilled(pic, empty, h), SlotFilled(pic, filled, h))
		}
	}
}

// A special tab is read at 2160 too, and a stack of 1,000 and more is
// read with the normal tab's figures.
func TestSpecialTabAt2160ReadsLargeStacks(t *testing.T) {
	const w, h = 3840, 2160
	tab := tabAt(t, w, h, "orbs", "keyboard")
	pic := solid(w, h, 8, 8, 10)
	stacks := map[image.Rectangle]string{}
	for i, s := range tab.Slots {
		if len(s.Names()) == 0 {
			continue
		}
		paintSlot(pic, s.Rect, s.Names()[0])
		if i < 2 && s.Rect.Dx() == figCell {
			stack := []string{"1000", "4321"}[i]
			drawFigures(pic, stack, s.Rect.Min.X+16, s.Rect.Min.Y+12)
			stacks[s.Rect] = stack
		}
	}
	if len(stacks) != 2 {
		t.Fatalf("slots at 2160 are not %d pixels: %v", figCell, tab.Slots[0].Rect)
	}
	read, ok := ReadSpecialTab(pic, w, h, colourAgreer)
	if !ok || read.Kind != "orbs" || read.Placement != "keyboard" {
		t.Fatalf("read %s/%s %v", read.Kind, read.Placement, ok)
	}
	seen := 0
	for _, s := range read.Slots {
		if want, ok := stacks[s.Rect]; ok {
			seen++
			if want != strconv.Itoa(s.Stack) {
				t.Errorf("%s: stack %d, want %s", s.Item, s.Stack, want)
			}
		}
	}
	if seen != len(stacks) {
		t.Fatalf("%d of the %d stacked slots read", seen, len(stacks))
	}
}

// A normal tab, even one full of a single currency, is no special tab, at
// any of the three heights.
func TestNormalTabIsNotASpecialTab(t *testing.T) {
	for _, h := range []int{1080, 1440, 2160} {
		w := h * 16 / 9
		for _, side := range []int{12, 24} {
			for _, item := range []string{"Exalted Orb", "Orb of Transmutation", "Divine Orb"} {
				g := StashGuess(h, side)
				pic := solid(w, h, 8, 8, 10)
				for r := 0; r < g.Rows; r++ {
					for c := 0; c < g.Cols; c++ {
						paintSlot(pic, g.Rect(c, r), item)
					}
				}
				if read, ok := ReadSpecialTab(pic, w, h, colourAgreer); ok {
					t.Errorf("%d, %d×%d of %s: read as %s/%s (agreed %d of %d)", h, side, side, item, read.Kind, read.Placement, read.Agreed, read.Checked)
				}
			}
		}
	}
}
