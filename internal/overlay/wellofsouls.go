package overlay

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// GamePanels is what one read of the game found: the Well of Souls window
// (IsWell set), or else the rows of Expedition's Runeshape Combinations
// panel; positions in pixels of the game's client area.
type GamePanels struct {
	Runes  []RuneRow
	Well   WellPanel
	IsWell bool
}

// WellPanel is the Well of Souls window read off the screen. Reveal is set
// while the window still waits for its Reveal press (no options yet);
// otherwise Options are the modifiers offered, top to bottom, and Right is
// where the options' panel ends on the right.
type WellPanel struct {
	Reveal  bool
	Options []WellOption
	Right   float64
}

// WellOption is one offered modifier: its text as read, every line of a
// hybrid or wrapped modifier joined, its box in the pixels of the image read
// and the height of one of its lines.
type WellOption struct {
	Text       string
	X, Y, W, H float64
	LineH      float64
}

// wellPanelHalf is half the options' panel's width in widths of the title's
// text (measured at 4K, the same at 2000 pixels wide).
const wellPanelHalf = 1.78

// FindWellOfSouls finds the Well of Souls window among the lines read off an
// image width pixels wide. The window sits at no fixed place (an open
// inventory moves it to the left), so it is found by its title with its
// Confirm or Reveal button below it; the minimap's label of the same name has
// no button. The offered modifiers are the centred lines between the two.
func FindWellOfSouls(lines []OcrLine, width float64) (WellPanel, bool) {
	for _, title := range lines {
		if !strings.Contains(ocrKey(title.Text), "WELLOFSOULS") {
			continue
		}
		cx := title.X + title.W/2
		button, found := OcrLine{}, false
		for _, l := range lines {
			key := ocrKey(l.Text)
			if (key == "CONFIRM" || key == "REVEAL") && l.Y > title.Y+title.H &&
				abs(int(l.X+l.W/2-cx)) < int(max(title.W, width*0.05)) && (!found || l.Y < button.Y) {
				button, found = l, true
			}
		}
		if !found {
			continue
		}
		if ocrKey(button.Text) == "REVEAL" {
			return WellPanel{Reveal: true}, true
		}
		var picked []OcrLine
		for _, l := range lines {
			if l.Y > title.Y+title.H && l.Y+l.H <= button.Y+1 && abs(int(l.X+l.W/2-cx)) < int(width*0.2) && letters(l.Text) >= 2 {
				picked = append(picked, l)
			}
		}
		panel := WellPanel{Options: wellOptions(picked), Right: cx + wellPanelHalf*title.W}
		// A misread title must not put the panel's edge over an option.
		for _, o := range panel.Options {
			panel.Right = max(panel.Right, o.X+o.W+o.LineH/2)
		}
		return panel, true
	}
	return WellPanel{}, false
}

// wellOptions groups the lines into modifiers: pieces of one line (the
// recognizer may split a line) and the lines of a hybrid modifier belong
// together; a modifier box apart from the next is several line heights away.
func wellOptions(lines []OcrLine) []WellOption {
	slices.SortFunc(lines, func(a, b OcrLine) int { return cmp.Compare(a.Y, b.Y) })
	var out []WellOption
	var parts [][]OcrLine
	for _, l := range lines {
		if n := len(parts); n > 0 {
			last := parts[n-1]
			bottom := 0.0
			for _, p := range last {
				bottom = max(bottom, p.Y+p.H)
			}
			if l.Y-bottom < 0.9*l.H {
				parts[n-1] = append(last, l)
				continue
			}
		}
		parts = append(parts, []OcrLine{l})
	}
	for _, group := range parts {
		// Reading order: rows, then left to right within a row.
		slices.SortFunc(group, func(a, b OcrLine) int {
			if a.Y+a.H/2 < b.Y || b.Y+b.H/2 < a.Y {
				return cmp.Compare(a.Y, b.Y)
			}
			return cmp.Compare(a.X, b.X)
		})
		o := WellOption{X: group[0].X, Y: group[0].Y, LineH: group[0].H}
		right, bottom := 0.0, 0.0
		var text []string
		for _, l := range group {
			text = append(text, strings.TrimSpace(l.Text))
			o.X, o.Y = min(o.X, l.X), min(o.Y, l.Y)
			right, bottom = max(right, l.X+l.W), max(bottom, l.Y+l.H)
			o.LineH = max(o.LineH, l.H)
		}
		o.W, o.H, o.Text = right-o.X, bottom-o.Y, strings.Join(text, "\n")
		out = append(out, o)
	}
	return out
}

func letters(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}
