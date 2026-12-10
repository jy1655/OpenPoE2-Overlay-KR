package invscan

import (
	_ "embed"
	"encoding/json"
	"image"
	"math"
	"sort"
	"sync"
)

// Special stash tabs (currency, essence, delirium, breach, ritual, abyss,
// expedition, tablets, the socketable sub-tabs) give every item a fixed
// slot, so a slot's place is its item's identity: tiered currency shares
// its art and can only be told apart that way. The layout table is
// poe2pricer's (saxe78/poe2pricer, MIT, see NOTICE), measured at 2560×1440
// in the keyboard UI: the tab hangs on the client's left edge and scales
// with the height; the controller UI shows it further right and lower, and
// a tab inside a stash folder sits lower under the folder's second row.
//
// Unlike poe2pricer, which tells the tab by its background art, the tab is
// told here by its filled slots: each layout's filled slots are compared
// with the icons of the items the layout puts there, and the layout whose
// slots agree is the tab. No game art is shipped.
//
//go:embed data/special_tabs.json
var specialTabsJSON []byte

type specialSpec struct {
	X, Y         float64
	W, H         float64
	Name         string
	Free         bool
	Alternatives []string
}

type specialLayout struct {
	ReferenceHeight  float64
	ReferenceWidth   float64
	ControllerOffset struct{ X, Y float64 }
	FolderDrop       float64
	Tabs             []struct {
		Kind  string
		Slots []specialSpec
	}
}

var specialTable = sync.OnceValue(func() specialLayout {
	var l specialLayout
	_ = json.Unmarshal(specialTabsJSON, &l)
	return l
})

// SpecialKinds are the tab kinds the table knows, in its order.
func SpecialKinds() []string {
	var out []string
	for _, t := range specialTable().Tabs {
		out = append(out, t.Kind)
	}
	return out
}

// SpecialSlot is one slot of a special tab placed in the picture.
type SpecialSlot struct {
	// Name is the item the table puts there ("" for a free slot, which
	// takes any item, and for one shared by Alternatives).
	Name         string
	Free         bool
	Alternatives []string
	Rect         image.Rectangle
}

// Names are the items the slot may hold (nil for a free slot).
func (s SpecialSlot) Names() []string {
	if len(s.Alternatives) > 0 {
		return s.Alternatives
	}
	if s.Name != "" {
		return []string{s.Name}
	}
	return nil
}

// SpecialTab is a tab kind placed in a client area: one of its UI
// placements.
type SpecialTab struct {
	Kind      string
	Placement string // "keyboard", "controller", "folder"
	Slots     []SpecialSlot
}

// SpecialCandidates are every tab kind at every placement for a client
// area of w×h pixels, slots that fall outside it left out.
func SpecialCandidates(w, h int) []SpecialTab {
	l := specialTable()
	if l.ReferenceHeight <= 0 || h <= 0 {
		return nil
	}
	s := float64(h) / l.ReferenceHeight
	// The controller UI keeps its distance to the middle on a wider
	// picture (half the extra width) and stands a little further right on
	// a narrower one (poe2pricer's Tuning.Stash).
	wider := float64(w)/s - l.ReferenceWidth
	shift := 5.0
	if wider >= 0 {
		shift = wider / 2
	}
	placements := []struct {
		name   string
		dx, dy float64
	}{
		{"keyboard", 0, 0},
		{"controller", l.ControllerOffset.X + shift, l.ControllerOffset.Y},
		{"folder", 0, l.FolderDrop},
	}
	bounds := image.Rect(0, 0, w, h)
	var out []SpecialTab
	for _, p := range placements {
		for _, t := range l.Tabs {
			tab := SpecialTab{Kind: t.Kind, Placement: p.name}
			for _, sp := range t.Slots {
				cx, cy := (sp.X+p.dx)*s, (sp.Y+p.dy)*s
				r := image.Rect(int(math.Round(cx-sp.W*s/2)), int(math.Round(cy-sp.H*s/2)), int(math.Round(cx+sp.W*s/2)), int(math.Round(cy+sp.H*s/2)))
				if !r.In(bounds) {
					continue
				}
				tab.Slots = append(tab.Slots, SpecialSlot{Name: sp.Name, Free: sp.Free, Alternatives: sp.Alternatives, Rect: r})
			}
			if len(tab.Slots) > 0 {
				out = append(out, tab)
			}
		}
	}
	return out
}

// SpecialArea is the part of a w×h client area any special tab can lie in.
func SpecialArea(w, h int) image.Rectangle {
	var r image.Rectangle
	for _, t := range SpecialCandidates(w, h) {
		for _, s := range t.Slots {
			r = r.Union(s.Rect)
		}
	}
	if r.Empty() {
		return r
	}
	pad := int(0.02 * float64(h))
	return image.Rect(0, 0, r.Max.X+pad, r.Max.Y+pad).Intersect(image.Rect(0, 0, w, h))
}

// Thresholds from poe2pricer's Tuning.Stash (measured at 1440, scaled):
// a filled slot shows the blue item ground in a ring just inside its frame
// (filled at least .145, empty at most .04) and bright art (95th percentile
// of the brightest channel: filled at least 147, empty at most 115).
const (
	slotMinGround = 0.05
	slotMinBright = 130
	slotRing      = 6.0 / 1440 // of the height
	slotInset     = 5.0 / 1440
)

// SlotFilled tells a slot holding an item from an empty one, whose item
// shows as a grey silhouette on a dark ground.
func SlotFilled(pic Img, r image.Rectangle, height int) bool {
	inset := max(1, int(math.Round(slotInset*float64(height))))
	ring := max(2, int(math.Round(slotRing*float64(height))))
	in := r.Inset(inset).Intersect(image.Rect(0, 0, pic.W, pic.H))
	if in.Dx() <= 2*ring || in.Dy() <= 2*ring {
		return false
	}
	var hist [256]int
	all, blue := 0, 0
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			i := (y*pic.W + x) * 3
			red, green, b := pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2]
			hist[min(255, max(0, int(max(red, green, b))))]++
			if x >= in.Min.X+ring && x < in.Max.X-ring && y >= in.Min.Y+ring && y < in.Max.Y-ring {
				continue
			}
			all++
			if ground(red, green, b) {
				blue++
			}
		}
	}
	if all == 0 || float64(blue)/float64(all) < slotMinGround {
		return false
	}
	above, n := in.Dx()*in.Dy()/20, 0
	for v := 255; v >= 0; v-- {
		if n += hist[v]; n > above {
			return v >= slotMinBright
		}
	}
	return false
}

// Agreer tells how well a slot's picture (cut with Pad around it) shows one
// of the named items: the best name and its score (−1: no icon known).
// side is the slot's side in pixels, for the matcher of that size.
type Agreer func(cell Img, side int, names []string) (string, float64)

// SpecialRead is a special tab read off the picture.
type SpecialRead struct {
	Kind, Placement string
	Slots           []SpecialSlotRead
	// Checked and Agreed are how many filled slots were compared with the
	// table's items and how many agreed.
	Checked, Agreed int
}

// SpecialSlotRead is a filled slot: its item (Name "" for a free slot,
// which the caller names by its icon) and the stack written on it.
type SpecialSlotRead struct {
	SpecialSlot
	Item string
	Marks
}

// AgreeMin is the rough shape score a slot's item must reach to count as
// the table's. Chosen below the inventory's accepted items (0.82–0.98) and
// above other icons of the same shape class; to be measured on live tabs.
const AgreeMin = 0.62

// specialSample is how many filled slots of a layout are compared at most.
const specialSample = 8

// ReadSpecialTab finds which special tab the picture shows and reads its
// filled slots. ok is false when no layout's slots agree with its items
// (a normal tab, another window, an empty special tab).
func ReadSpecialTab(pic Img, w, h int, agree Agreer) (SpecialRead, bool) {
	type cand struct {
		tab             SpecialTab
		filled          []int
		checked, agreed int
		names           map[int]string
	}
	var cands []cand
	for _, t := range SpecialCandidates(w, h) {
		c := cand{tab: t, names: map[int]string{}}
		for i, s := range t.Slots {
			if SlotFilled(pic, s.Rect, h) {
				c.filled = append(c.filled, i)
			}
		}
		if len(c.filled) == 0 {
			continue
		}
		// Compare an even spread of the filled slots that have a fixed item;
		// large slots (a breach ring's 2×2) keep to the table alone.
		var checkable []int
		for _, i := range c.filled {
			s := t.Slots[i]
			if len(s.Names()) > 0 && s.Rect.Dx() <= s.Rect.Dy()*5/4 && float64(s.Rect.Dx()) <= 85.0/1440*float64(h) {
				checkable = append(checkable, i)
			}
		}
		step := max(1, len(checkable)/specialSample)
		for k := 0; k < len(checkable) && c.checked < specialSample; k += step {
			i := checkable[k]
			s := t.Slots[i]
			pad := Pad(float64(s.Rect.Dx()))
			name, score := agree(pic.crop(s.Rect.Inset(-pad)), s.Rect.Dx(), s.Names())
			if score < -0.5 {
				continue // no icon of the item: says nothing
			}
			c.checked++
			if score >= AgreeMin {
				c.agreed++
				c.names[i] = name
			}
		}
		cands = append(cands, c)
	}
	sort.SliceStable(cands, func(a, b int) bool {
		if cands[a].agreed != cands[b].agreed {
			return cands[a].agreed > cands[b].agreed
		}
		return cands[a].agreed*cands[b].checked > cands[b].agreed*cands[a].checked
	})
	if len(cands) == 0 {
		return SpecialRead{}, false
	}
	best := cands[0]
	if !specialAccepted(best.checked, best.agreed) {
		return SpecialRead{}, false
	}
	read := SpecialRead{Kind: best.tab.Kind, Placement: best.tab.Placement, Checked: best.checked, Agreed: best.agreed}
	for _, i := range best.filled {
		s := best.tab.Slots[i]
		r := SpecialSlotRead{SpecialSlot: s, Item: s.Name}
		if len(s.Alternatives) > 0 {
			if name, ok := best.names[i]; ok {
				r.Item = name
			} else {
				pad := Pad(float64(s.Rect.Dx()))
				name, score := agree(pic.crop(s.Rect.Inset(-pad)), s.Rect.Dx(), s.Alternatives)
				if score >= AgreeMin {
					r.Item = name
				} else {
					r.Item = ""
				}
			}
		}
		read.Slots = append(read.Slots, r)
	}
	parallel(len(read.Slots), func(i int) {
		read.Slots[i].Marks = ReadMarks(pic, read.Slots[i].Rect)
	})
	return read, true
}

// specialAccepted: at least two compared slots agree (one when only one
// could be compared) and no fewer than three in five.
func specialAccepted(checked, agreed int) bool {
	return checked > 0 && agreed >= min(2, checked) && agreed*5 >= checked*3
}

// SpecialFilledCount is how many slots of the kind's keyboard placement are
// filled; for tests and the debug dump.
func SpecialFilledCount(pic Img, w, h int, kind string) int {
	n := 0
	for _, t := range SpecialCandidates(w, h) {
		if t.Kind == kind && t.Placement == "keyboard" {
			for _, s := range t.Slots {
				if SlotFilled(pic, s.Rect, h) {
					n++
				}
			}
		}
	}
	return n
}
