package overlay

import (
	"cmp"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The Ritual reward window shows its items as pictures (read by their
// icons, invscan); the text read off the screen adds what the pictures do
// not tell: the hovered item's tooltip, with its name and tribute cost, and
// the tribute the player has to spend. The game writes these in its own
// language: "Tribute" in English, "공물 점수" in Korean (PoE2DB kr/Ritual),
// deferring "Defer" / "보류".

// tributeWords and deferWords are the words a cost line holds, folded
// (ocrKey) where Latin, as written where Korean.
var (
	tributeWords = []string{"TRIBUTE", "공물"}
	deferWords   = []string{"DEFER", "보류"}
	ocrNumberRE  = regexp.MustCompile(`\d[\d,.\s]*\d|\d`)
)

// lineHas tells whether a line holds one of the words, ignoring case and
// the spaces the recognizer puts between Korean syllables.
func lineHas(text string, words []string) bool {
	flat := strings.ToUpper(strings.Join(strings.Fields(ocrFold.Replace(text)), ""))
	for _, w := range words {
		if strings.Contains(flat, w) {
			return true
		}
	}
	return false
}

// lineNumber is the first whole number on the line ("1,234" is 1234); -1
// when there is none. A recognizer reading the thousands mark as a dot or
// a space is followed: the game writes no fractions of tribute.
func lineNumber(text string) int {
	m := ocrNumberRE.FindString(text)
	if m == "" {
		return -1
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, m)
	n, err := strconv.Atoi(digits)
	if err != nil || n > 10_000_000 {
		return -1
	}
	return n
}

// RitualTooltip is the hovered item's tooltip read off the screen.
type RitualTooltip struct {
	// Name is the item as the names list writes it (the game's language).
	Name string
	// Cost is the tribute it costs, Defer what deferring it costs; 0 when
	// not read.
	Cost, Defer int
	// Line is the title's line.
	Line OcrLine
}

// ParseRitualTooltip finds the tooltip of the item under the cursor: the
// line naming an item nearest the cursor (the game opens the tooltip right
// above the item), and the tribute lines under that title. ok is false when
// no item name was read.
func ParseRitualTooltip(lines []OcrLine, cursorX, cursorY float64, names []string) (RitualTooltip, bool) {
	keys := nameKeys(names)
	best, bestDistance := -1, math.Inf(1)
	var bestName string
	for i, l := range lines {
		_, rest := splitCount(l.Text)
		name, ok := matchRowName(rest, keys)
		if !ok {
			continue
		}
		if d := cursorDistance(l, cursorX, cursorY); d < bestDistance {
			best, bestDistance, bestName = i, d, name
		}
	}
	if best < 0 {
		return RitualTooltip{}, false
	}
	title := lines[best]
	tip := RitualTooltip{Name: bestName, Line: title}
	// The cost lines lie under the title, within the tooltip's width
	// (centred on the title), down to the item: a few dozen lines at most.
	half := max(title.W, 8*title.H)
	for _, l := range lines {
		if l.Y <= title.Y || l.Y > title.Y+30*title.H || math.Abs((l.X+l.W/2)-(title.X+title.W/2)) > half {
			continue
		}
		if !lineHas(l.Text, tributeWords) && !lineHas(l.Text, deferWords) {
			continue
		}
		n := lineNumber(l.Text)
		if n <= 0 {
			continue
		}
		if lineHas(l.Text, deferWords) {
			if tip.Defer == 0 {
				tip.Defer = n
			}
		} else if tip.Cost == 0 {
			tip.Cost = n
		}
	}
	return tip, true
}

// ParseRitualTribute is the tribute the player has, written under the
// window's grid (below gridBottom, within the grid's width): the first
// tribute line there with a number; -1 when none is read.
func ParseRitualTribute(lines []OcrLine, gridLeft, gridRight, gridBottom float64) int {
	lines = slices.Clone(lines)
	slices.SortFunc(lines, func(a, b OcrLine) int { return cmp.Compare(a.Y, b.Y) })
	for _, l := range lines {
		if l.Y < gridBottom || l.X+l.W < gridLeft || l.X > gridRight || l.Y > gridBottom+(gridRight-gridLeft)/3 {
			continue
		}
		if lineHas(l.Text, tributeWords) && !lineHas(l.Text, deferWords) {
			if n := lineNumber(l.Text); n >= 0 {
				return n
			}
		}
	}
	return -1
}

// RitualItem is one priced reward of the window for the ranking: its worth
// (Exalted), and its tribute and deferral costs when read (0: unknown).
type RitualItem struct {
	ValueEx     float64
	Cost, Defer int
}

// RitualRank is where an item stands. Rank orders the items worth buying
// now (1 = best), by worth per tribute where the cost is known, ahead of
// those ranked by worth alone; DeferRank orders those the tribute at hand
// does not reach, by worth: the ones to defer to a later ritual. PerTribute
// is the worth of 100 tribute spent on it (Exalted), 0 when unknown. Both
// ranks are 0 for an item without a price.
type RitualRank struct {
	Rank, DeferRank int
	PerTribute      float64
}

// RankRitual ranks the items; available is the tribute at hand (−1 when
// not read: every item counts as affordable).
func RankRitual(items []RitualItem, available int) []RitualRank {
	out := make([]RitualRank, len(items))
	var buy, deferred []int
	for i, it := range items {
		if it.ValueEx <= 0 {
			continue
		}
		if it.Cost > 0 {
			out[i].PerTribute = it.ValueEx / float64(it.Cost) * 100
		}
		if available >= 0 && it.Cost > available {
			deferred = append(deferred, i)
		} else {
			buy = append(buy, i)
		}
	}
	slices.SortStableFunc(buy, func(a, b int) int {
		ka, kb := items[a].Cost > 0, items[b].Cost > 0
		if ka != kb {
			if ka {
				return -1
			}
			return 1
		}
		if ka {
			return cmp.Compare(out[b].PerTribute, out[a].PerTribute)
		}
		return cmp.Compare(items[b].ValueEx, items[a].ValueEx)
	})
	slices.SortStableFunc(deferred, func(a, b int) int { return cmp.Compare(items[b].ValueEx, items[a].ValueEx) })
	for r, i := range buy {
		out[i].Rank = r + 1
	}
	for r, i := range deferred {
		out[i].DeferRank = r + 1
	}
	return out
}

// ReadScreenText reads the text of a captured picture with the recognizer
// of the game's language (SetOCRLanguage), in the picture's pixels.
func ReadScreenText(img *image.RGBA) ([]OcrLine, error) {
	return recognizeRGBA(img)
}
