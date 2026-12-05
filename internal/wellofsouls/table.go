// Package wellofsouls finds the tiers of the modifiers the Well of Souls
// offers, from the theoretical craft's modifier tables.
//
// The window shows each modifier with its rolled values only, and not the
// item it goes on, while a tier depends on the item's kind (+110 to maximum
// Life is the best tier on a ring and a middling one on a body armour). The
// kind is taken from the last item the player copied when all three
// modifiers can roll on it, and otherwise narrowed down to the kinds all
// three modifiers can roll on together; a tier that still differs between
// those kinds is given as a span.
package wellofsouls

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Table is every modifier the Well can offer, by its text with the numbers
// taken out.
type Table struct {
	byKey map[string][]row
	keys  []string
	// worst is the lowest tier's number of one modifier group on one page
	// of one pool. Tiers are numbered across the group, which may hold other
	// modifiers too, so the numbers of one modifier can skip (T8, T6, T4…).
	worst map[string]int
	// pages are the craft pages of an item class ("Boots": Boots_str, …).
	pages map[string][]string
}

type row struct {
	page, pool, affix, lord, families string
	tier                              int
	ranges                            [][2]float64
}

type modsFile struct {
	Page string `json:"page"`
	Mods []struct {
		Pool     string   `json:"pool"`
		Affix    string   `json:"affix"`
		Name     string   `json:"name"`
		Tier     int      `json:"tier"`
		Text     string   `json:"text"`
		Families []string `json:"families"`
		Ranges []struct {
			Min float64 `json:"min"`
			Max float64 `json:"max"`
		} `json:"ranges"`
	} `json:"mods"`
}

type classesFile struct {
	Classes []struct {
		ItemClass string `json:"itemClass"`
		Variants  []struct {
			Page string `json:"page"`
		} `json:"variants"`
	} `json:"classes"`
}

// Load reads the craft's tables from dir in fsys (classes.json and the
// *.mods.json pages). Only the pools the Well draws from are kept: the
// normal modifiers and the Abyss lords' desecrated ones.
func Load(fsys fs.FS, dir string) (*Table, error) {
	t := &Table{byKey: map[string][]row{}, worst: map[string]int{}, pages: map[string][]string{}}
	raw, err := fs.ReadFile(fsys, path.Join(dir, "classes.json"))
	if err != nil {
		return nil, err
	}
	var classes classesFile
	if err := json.Unmarshal(raw, &classes); err != nil {
		return nil, fmt.Errorf("classes.json: %w", err)
	}
	for _, c := range classes.Classes {
		for _, v := range c.Variants {
			t.pages[c.ItemClass] = append(t.pages[c.ItemClass], v.Page)
		}
	}
	files, err := fs.Glob(fsys, path.Join(dir, "*.mods.json"))
	if err != nil {
		return nil, err
	}
	for _, name := range files {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var page modsFile
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, m := range page.Mods {
			if m.Pool != "normal" && m.Pool != "desecrated" {
				continue
			}
			key, ranges := template(m.Text)
			if key == "" {
				continue
			}
			r := row{page: page.Page, pool: m.Pool, affix: m.Affix, tier: m.Tier, ranges: ranges,
				families: strings.Join(m.Families, ",")}
			if m.Pool == "desecrated" {
				r.lord = strings.TrimPrefix(strings.TrimSuffix(m.Name, "'s"), "of ")
			}
			if _, ok := t.byKey[key]; !ok {
				t.keys = append(t.keys, key)
			}
			t.byKey[key] = append(t.byKey[key], r)
			t.worst[r.group()] = max(t.worst[r.group()], m.Tier)
		}
	}
	if len(t.byKey) == 0 {
		return nil, fmt.Errorf("no modifiers in %s", dir)
	}
	return t, nil
}

func (r row) group() string { return r.page + "|" + r.pool + "|" + r.affix + "|" + r.families }

// Option is what the Well's label says about one offered modifier. Found
// is false when the text matched no modifier. Lord names the Abyss lord of a
// desecrated lord modifier (its own single tier). TierLo..TierHi is the tier
// (1 the best), a span when the item's kind is unclear, and OfLo..OfHi the
// number of the modifier group's lowest tier; all 0 when the value fits no
// tier. Min..Max is the matched tier's range of the first value, when one
// tier matched.
type Option struct {
	Text   string  `json:"text"`
	Found  bool    `json:"found"`
	Lord   string  `json:"lord"`
	TierLo int     `json:"tierLo"`
	TierHi int     `json:"tierHi"`
	OfLo   int     `json:"ofLo"`
	OfHi   int     `json:"ofHi"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

// Options gives the labels of the offered modifiers, read off the screen.
// class is the item class of the last item the player copied ("" for none);
// it is used only when every offered modifier can roll on it.
func (t *Table) Options(texts []string, class string) []Option {
	keys := make([]string, len(texts))
	values := make([][]float64, len(texts))
	for i, text := range texts {
		keys[i], values[i] = t.match(text)
	}
	// The pages every offered modifier can roll on with the value read; with
	// none (a misread value), the pages they can roll on at all.
	common := t.commonPages(keys, values, true)
	if len(common) == 0 {
		common = t.commonPages(keys, values, false)
	}
	if pages := t.pages[class]; len(pages) > 0 && len(common) > 0 {
		narrowed := map[string]bool{}
		for _, p := range pages {
			if common[p] {
				narrowed[p] = true
			}
		}
		if len(narrowed) > 0 {
			common = narrowed
		}
	}
	out := make([]Option, len(texts))
	for i, text := range texts {
		out[i] = t.option(text, keys[i], values[i], common)
	}
	return out
}

// commonPages is the pages every matched modifier is on, its value fitting
// one of its tiers there when fitting is set; nil when no modifier matched.
func (t *Table) commonPages(keys []string, values [][]float64, fitting bool) map[string]bool {
	var common map[string]bool
	for i, key := range keys {
		if key == "" {
			continue
		}
		has := map[string]bool{}
		for _, r := range t.byKey[key] {
			if (common == nil || common[r.page]) && (!fitting || r.fits(values[i])) {
				has[r.page] = true
			}
		}
		common = has
	}
	return common
}

func (t *Table) option(text, key string, values []float64, pages map[string]bool) Option {
	o := Option{Text: text}
	if key == "" {
		return o
	}
	o.Found = true
	var fit []row
	for _, r := range t.byKey[key] {
		if (len(pages) == 0 || pages[r.page]) && r.fits(values) {
			fit = append(fit, r)
		}
	}
	if len(fit) == 0 {
		return o
	}
	// A value that fits a normal tier and a lord's modifier alike is read as
	// the normal one; a lord's is named only when nothing else fits.
	if slices.ContainsFunc(fit, func(r row) bool { return r.lord == "" }) {
		fit = slices.DeleteFunc(fit, func(r row) bool { return r.lord != "" })
	} else {
		o.Lord = fit[0].lord
	}
	o.TierLo, o.TierHi = math.MaxInt, 0
	o.OfLo, o.OfHi = math.MaxInt, 0
	for _, r := range fit {
		of := t.worst[r.group()]
		o.TierLo, o.TierHi = min(o.TierLo, r.tier), max(o.TierHi, r.tier)
		o.OfLo, o.OfHi = min(o.OfLo, of), max(o.OfHi, of)
	}
	first := fit[0].ranges
	if len(first) > 0 && !slices.ContainsFunc(fit, func(r row) bool { return len(r.ranges) == 0 || r.ranges[0] != first[0] }) {
		o.Min, o.Max = first[0][0], first[0][1]
	}
	return o
}

// fits reports whether the values read lie in the row's ranges, in order.
func (r row) fits(values []float64) bool {
	if len(values) != len(r.ranges) {
		return false
	}
	for i, v := range values {
		lo, hi := math.Abs(r.ranges[i][0]), math.Abs(r.ranges[i][1])
		if lo > hi {
			lo, hi = hi, lo
		}
		if v < lo-1e-9 || v > hi+1e-9 {
			return false
		}
	}
	return true
}

// match finds the modifier a line read off the screen is, allowing a
// letter or two misread in a long line. It returns "" for none.
func (t *Table) match(text string) (string, []float64) {
	key, values := reading(text)
	if key == "" {
		return "", nil
	}
	if _, ok := t.byKey[key]; ok {
		return key, values
	}
	allowed := len(key) / 12
	if allowed == 0 {
		return "", nil
	}
	best, bestDist, tie := "", allowed+1, false
	for _, k := range t.keys {
		if strings.Count(k, "#") != strings.Count(key, "#") || abs(len(k)-len(key)) > allowed {
			continue
		}
		d := editDistance(k, key)
		switch {
		case d < bestDist:
			best, bestDist, tie = k, d, false
		case d == bestDist:
			tie = true
		}
	}
	if best == "" || tie {
		return "", nil
	}
	return best, values
}

// rangeRE is a value of a modifier's text: a range "(5–8)" or a number.
var rangeRE = regexp.MustCompile(`\(\s*(-?\d+(?:\.\d+)?)\s*[–—-]\s*(-?\d+(?:\.\d+)?)\s*\)|-?\d+(?:\.\d+)?`)

// numberRE is a value as the Well shows it.
var numberRE = regexp.MustCompile(`\d+(?:\.\d+)?`)

// template turns a modifier's text into its key and value ranges: "+(5–8)
// to Strength" is "#tostrength" with 5..8.
func template(text string) (string, [][2]float64) {
	var ranges [][2]float64
	keyed := rangeRE.ReplaceAllStringFunc(text, func(m string) string {
		parts := rangeRE.FindStringSubmatch(m)
		if parts[1] != "" {
			lo, _ := strconv.ParseFloat(parts[1], 64)
			hi, _ := strconv.ParseFloat(parts[2], 64)
			ranges = append(ranges, [2]float64{lo, hi})
		} else {
			v, _ := strconv.ParseFloat(m, 64)
			ranges = append(ranges, [2]float64{v, v})
		}
		return "#"
	})
	return keyOf(keyed), ranges
}

// reading turns a line read off the screen into its key and values: "+7 TO
// STRENGTH" is "#tostrength" with 7.
func reading(text string) (string, []float64) {
	var values []float64
	keyed := numberRE.ReplaceAllStringFunc(text, func(m string) string {
		v, _ := strconv.ParseFloat(m, 64)
		values = append(values, v)
		return "#"
	})
	return keyOf(keyed), values
}

// keyOf keeps the letters, in lower case, and the value marks: spacing,
// signs and line breaks vary between the table and the screen.
func keyOf(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r == '#' || unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	if strings.Trim(b.String(), "#") == "" {
		return ""
	}
	return b.String()
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Pages lists the craft pages known for an item class, for tests and logs.
func (t *Table) Pages(class string) []string {
	return slices.Sorted(slices.Values(t.pages[class]))
}
