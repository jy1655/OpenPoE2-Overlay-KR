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
	// top..bottom and mid are where the options were looked for: between
	// the title and the button, about the window's middle.
	top, bottom, mid float64
}

// WellOption is one offered modifier: its text as read, every line of a
// hybrid or wrapped modifier joined, its box in the pixels of the image read
// and the height of one of its lines.
type WellOption struct {
	Text       string
	X, Y, W, H float64
	LineH      float64
	// Reads are the modifier's text in every read of the screen, Text's
	// own first, when it was read more than once: the recognizer may drop
	// or misread a number in one read and not in the next.
	Reads []string
}

// wellPanelHalf is half the options' panel's width in distances from the
// title's middle down to the button's (measured at 4K and at 1920 wide; the
// title's own width differs by language).
const wellPanelHalf = 0.484

// wellWords are the window's title and its two buttons as the game writes
// them, per game language. A title is matched by a part of it: the
// recognizer loses the first word of some in the title's ornate frame.
var wellWords = func() []wellWord {
	words := []wellWord{
		{"Well of Souls", "Confirm", "Reveal"},
		{"Brunnen der Seele", "Bestätigen", ""},
		{"Puits des âmes", "Confirmer", "Révéler"},
		{"Pozo de las almas", "Confirmar", ""},
		{"Poço das Almas", "Confirmar", ""},
		{"Колодец душ", "Подтвердить", ""},
		{"魂の井戸", "確認", ""},
		{"혼의 우물", "확인", ""},
		{"靈魂之井", "確認", ""},
		{"Ruhlar Çukuru", "Onayla", "Açığa Çıkar"},
	}
	for i, w := range words {
		words[i] = wellWord{ocrKey(w.title), ocrKey(w.confirm), ocrKey(w.reveal)}
	}
	return words
}()

type wellWord struct{ title, confirm, reveal string }

// FindWellOfSouls finds the Well of Souls window among the lines read off an
// image width pixels wide. The window sits at no fixed place (an open
// inventory moves it to the left), so it is found by its title with its
// Confirm or Reveal button below it; the minimap's label of the same name has
// no button. The offered modifiers are the centred lines between the two.
// The area's name, shown large over the middle of the screen for a while
// after entering, reads as the title too: the lowest title counts.
func FindWellOfSouls(lines []OcrLine, width float64) (WellPanel, bool) {
	best, top, found := WellPanel{}, 0.0, false
	for _, title := range lines {
		key := ocrKey(title.Text)
		for _, word := range wellWords {
			if !strings.Contains(key, word.title) {
				continue
			}
			if panel, ok := wellPanel(lines, title, word, width); ok && (!found || title.Y > top) {
				best, top, found = panel, title.Y, true
			}
		}
	}
	return best, found
}

// wellTitle finds a line that reads as the window's title, the lowest one,
// whether or not a button was read under it.
func wellTitle(lines []OcrLine) (OcrLine, bool) {
	best, found := OcrLine{}, false
	for _, l := range lines {
		key := ocrKey(l.Text)
		for _, word := range wellWords {
			if strings.Contains(key, word.title) && (!found || l.Y > best.Y) {
				best, found = l, true
			}
		}
	}
	return best, found
}

// wellButtonDown is how far the button's middle is below the title's, in
// heights of the game's picture (measured at 4K and at 2000×1125).
const wellButtonDown = 0.4993

// wellButtonAt stands in for a Confirm button that was not read: a line at
// the button's place under the title, in the middle of the centred lines
// below the title (the title itself may be read in part, off the middle).
// What lies between is then read as the offered modifiers; whether they are
// modifiers at all is for the tables to say.
func wellButtonAt(lines []OcrLine, title OcrLine, width, height float64) (OcrLine, bool) {
	word := wellWord{}
	key := ocrKey(title.Text)
	for _, w := range wellWords {
		if strings.Contains(key, w.title) {
			word = w
		}
	}
	if word.confirm == "" {
		return OcrLine{}, false
	}
	cy := title.Y + title.H/2 + wellButtonDown*height
	cx, n := 0.0, 0
	for _, l := range lines {
		if l.Y > title.Y+title.H && l.Y+l.H < cy && abs(int(l.X+l.W/2-(title.X+title.W/2))) < int(width*0.05) && letters(l.Text) >= 2 {
			cx, n = cx+l.X+l.W/2, n+1
		}
	}
	if n == 0 {
		return OcrLine{}, false
	}
	cx /= float64(n)
	half := 0.006 * height
	return OcrLine{Text: word.confirm, X: cx - 4*half, Y: cy - half, W: 8 * half, H: 2 * half}, true
}

// isWellButton reports whether a line reads as one of the window's buttons
// in any language.
func isWellButton(text string) bool {
	key := ocrKey(text)
	if key == "" {
		return false
	}
	for _, word := range wellWords {
		if key == word.confirm || key == word.reveal {
			return true
		}
	}
	return false
}

// scaleBGRA resizes a BGRA image w pixels wide by scale, smoothly.
func scaleBGRA(pix []byte, w int, scale float64) ([]byte, int, int) {
	h := len(pix) / (w * 4)
	nw, nh := int(float64(w)*scale), int(float64(h)*scale)
	if nw < 1 || nh < 1 {
		return nil, 0, 0
	}
	out := make([]byte, nw*nh*4)
	for y := 0; y < nh; y++ {
		fy := (float64(y)+0.5)/scale - 0.5
		y0 := max(0, min(h-1, int(fy)))
		y1 := min(h-1, y0+1)
		ty := max(0, fy-float64(y0))
		for x := 0; x < nw; x++ {
			fx := (float64(x)+0.5)/scale - 0.5
			x0 := max(0, min(w-1, int(fx)))
			x1 := min(w-1, x0+1)
			tx := max(0, fx-float64(x0))
			for c := 0; c < 4; c++ {
				a := float64(pix[(y0*w+x0)*4+c])*(1-tx) + float64(pix[(y0*w+x1)*4+c])*tx
				b := float64(pix[(y1*w+x0)*4+c])*(1-tx) + float64(pix[(y1*w+x1)*4+c])*tx
				out[(y*nw+x)*4+c] = uint8(a*(1-ty) + b*ty + 0.5)
			}
		}
	}
	return out, nw, nh
}

// wellPanel is the window under a line that reads as its title.
func wellPanel(lines []OcrLine, title OcrLine, word wellWord, width float64) (WellPanel, bool) {
	cx := title.X + title.W/2
	// A title read in part is off the middle by some of its width; the
	// minimap's label is much further from any button.
	near := max(title.W/2, width*0.03)
	button, found := OcrLine{}, false
	for _, l := range lines {
		key := ocrKey(l.Text)
		if key == "" || (key != word.confirm && key != word.reveal) {
			continue
		}
		if l.Y > title.Y+title.H && abs(int(l.X+l.W/2-cx)) < int(near) && (!found || l.Y < button.Y) {
			button, found = l, true
		}
	}
	if !found {
		return WellPanel{}, false
	}
	if ocrKey(button.Text) == word.reveal {
		return WellPanel{Reveal: true}, true
	}
	// The button's text is read whole and sits in the window's middle.
	cx = button.X + button.W/2
	down := (button.Y + button.H/2) - (title.Y + title.H/2)
	panel := WellPanel{Right: cx + wellPanelHalf*down, top: title.Y + title.H, bottom: button.Y + 1, mid: cx}
	panel.Options = wellOptions(panel.offered(lines, width))
	// A misread button must not put the panel's edge over an option.
	for _, o := range panel.Options {
		panel.Right = max(panel.Right, o.X+o.W+o.LineH/2)
	}
	return panel, true
}

// offered are the lines of the offered modifiers: the centred ones between
// the title and the button.
func (p WellPanel) offered(lines []OcrLine, width float64) []OcrLine {
	var picked []OcrLine
	for _, l := range lines {
		if l.Y > p.top && l.Y+l.H <= p.bottom && abs(int(l.X+l.W/2-p.mid)) < int(width*0.2) && letters(l.Text) >= 2 {
			picked = append(picked, l)
		}
	}
	return picked
}

// eraseUnderlines paints over the lines the game draws under a modifier's
// keywords, in a BGRA image w pixels wide: the recognizer misreads a short
// underlined word, or drops it. lines are the text lines read in the image;
// an underline is a long, thin, bright run of pixels at a line's foot.
func eraseUnderlines(pix []byte, w int, lines []OcrLine) {
	h := len(pix) / (w * 4)
	bright := func(x, y int) bool {
		i := (y*w + x) * 4
		return 11*int(pix[i])+59*int(pix[i+1])+30*int(pix[i+2]) > 80*100
	}
	for _, l := range lines {
		minRun, thick := int(1.3*l.H), max(3, int(0.2*l.H))
		for y := max(0, int(l.Y+0.7*l.H)); y < min(h, int(l.Y+1.25*l.H)); y++ {
			for x := 0; x < w; x++ {
				if !bright(x, y) {
					continue
				}
				end := x
				for end < w && bright(end, y) {
					end++
				}
				if end-x >= minRun {
					// The run's band: the rows below it bright along most of it.
					rows := 1
					for y+rows < h && rows <= thick {
						n := 0
						for i := x; i < end; i++ {
							if bright(i, y+rows) {
								n++
							}
						}
						if n*10 < (end-x)*7 {
							break
						}
						rows++
					}
					if rows <= thick && y+rows+1 < h {
						for r := max(0, y-1); r <= y+rows; r++ {
							for i := max(0, x-1); i < min(w, end+1); i++ {
								copy(pix[(r*w+i)*4:(r*w+i)*4+4], []byte{0, 0, 0, 255})
							}
						}
					}
				}
				x = end
			}
		}
	}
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
