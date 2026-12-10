// Package iteminfo reads a copied item's modifiers against the craft
// window's tier tables (frontend/public/craft/data, from PoE2DB): each
// prefix and suffix gets its tier, how many tiers its family has, where its
// roll sits within the tier's range, and the item level the better tiers
// need. Implicit, rune and enchant lines get their roll from the ranges the
// advanced copy writes beside them.
//
// The idea of showing tiers and rolls on hover comes from Exile UI's item
// info tooltip (https://github.com/Lailloken/Exile-UI, MIT); this is a
// separate implementation over this app's own data.
//
// An item from the Korean client reaches the parser already in English
// (internal/overlay/locale.go), except the affix names in the headers, and
// any line the app could not translate stays Korean. Both are matched with
// the Korean texts of data/i18n-ko.json, as the craft page's import does
// (frontend/public/craft/import.mjs).
package iteminfo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"poe2filter/internal/overlay"
)

// Range is one value of a modifier's tier.
type Range struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Row is one modifier tier of a craft page.
type Row struct {
	SourceID string   `json:"source_id"`
	Pool     string   `json:"pool"`
	Affix    string   `json:"affix"`
	Name     string   `json:"name"`
	Families []string `json:"families"`
	Tier     int      `json:"tier"`
	Level    int      `json:"required_ilvl"`
	Text     string   `json:"text"`
	Ranges   []Range  `json:"ranges"`
}

type page struct {
	Mods []Row `json:"mods"`
}

type classes struct {
	Classes []struct {
		ItemClass string `json:"itemClass"`
		Variants  []struct {
			Page string `json:"page"`
		} `json:"variants"`
	} `json:"classes"`
	Bases map[string]string `json:"bases"`
}

// korean is the part of i18n-ko.json read here: modifier texts and affix
// names by source id ([text, name]), per page where a page words it
// differently, and item class and base names.
type korean struct {
	Mods     map[string][]string            `json:"mods"`
	PageMods map[string]map[string][]string `json:"pageMods"`
	Classes  map[string]string              `json:"classes"`
	Bases    map[string]string              `json:"bases"`
}

// Data reads the craft tables from a folder of the embedded frontend (or
// from disk in tests). Pages are read when first asked for and kept.
type Data struct {
	fsys fs.FS
	dir  string

	once    sync.Once
	err     error
	classes classes
	ko      korean

	mu    sync.Mutex
	pages map[string][]Row
}

// New reads the tables in dir of fsys.
func New(fsys fs.FS, dir string) *Data {
	return &Data{fsys: fsys, dir: dir, pages: map[string][]Row{}}
}

func (d *Data) read(name string, v any) error {
	raw, err := fs.ReadFile(d.fsys, path.Join(d.dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func (d *Data) load() error {
	d.once.Do(func() {
		if d.fsys == nil {
			d.err = errors.New("iteminfo: no craft data")
			return
		}
		if d.err = d.read("classes.json", &d.classes); d.err != nil {
			return
		}
		// Korean is optional: without it the English texts show.
		_ = d.read("i18n-ko.json", &d.ko)
	})
	return d.err
}

// Load reads the class list (and the Korean texts when there are any), so
// a folder without the tables is found out before the first item.
func (d *Data) Load() error { return d.load() }

func (d *Data) page(name string) ([]Row, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if rows, ok := d.pages[name]; ok {
		return rows, nil
	}
	var p page
	if err := d.read(name+".mods.json", &p); err != nil {
		return nil, err
	}
	d.pages[name] = p.Mods
	return p.Mods, nil
}

// Roll is one number of a line: the value and the range of its tier.
type Roll struct {
	Value float64 `json:"value"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	// Pct is where Value sits between Min and Max, 0 to 100 (100 when the
	// range is a single number).
	Pct float64 `json:"pct"`
}

// Mod is one modifier of the item as the item info card shows it.
type Mod struct {
	// Kind is "prefix", "suffix", "implicit", "rune", "enchant",
	// "corruption" or "unique".
	Kind string `json:"kind"`
	// Fractured, Desecrated and Crafted are the header's marks.
	Fractured  bool   `json:"fractured,omitempty"`
	Desecrated bool   `json:"desecrated,omitempty"`
	Crafted    bool   `json:"crafted,omitempty"`
	Name       string `json:"name,omitempty"`
	NameKo     string `json:"nameKo,omitempty"`
	// Text is the lines as copied (English), TextKo the same lines in
	// Korean with the item's numbers ("" when unknown).
	Text   string `json:"text"`
	TextKo string `json:"textKo,omitempty"`
	// Tier is the advanced copy's tier (T1 is the best; 0 when none).
	// Tiers counts the tiers of the family in the item's pool, BestTier is
	// the best one the item's level allows.
	Tier     int `json:"tier,omitempty"`
	Tiers    int `json:"tiers,omitempty"`
	BestTier int `json:"bestTier,omitempty"`
	// NextLevel is the item level the next better tier needs (0: none
	// better); TopLevel is the level of T1.
	NextLevel int `json:"nextLevel,omitempty"`
	TopLevel  int `json:"topLevel,omitempty"`
	// Rolls are the line's numbers that have a range; Pct their mean
	// position (-1 when no number has one).
	Rolls []Roll  `json:"rolls,omitempty"`
	Pct   float64 `json:"pct"`
	// Top marks the best tier of the family, or the best the item level
	// allows.
	Top bool `json:"top,omitempty"`
	// Matched tells the craft tables know the modifier.
	Matched bool `json:"matched"`
}

// Threshold is an item level above the item's at which better tiers of its
// modifiers become possible: Mods counts the modifiers that gain one there.
type Threshold struct {
	Level int `json:"level"`
	Mods  int `json:"mods"`
}

// Info is the item info card of one item.
type Info struct {
	Class     string `json:"class"`
	ClassKo   string `json:"classKo,omitempty"`
	Base      string `json:"base"`
	BaseKo    string `json:"baseKo,omitempty"`
	Rarity    string `json:"rarity"`
	ItemLevel int    `json:"itemLevel"`
	// Page is the craft page read (""when the class has none); Guessed
	// tells the base was not known and the class's first page was used.
	Page    string `json:"page,omitempty"`
	Guessed bool   `json:"guessed,omitempty"`
	Mods    []Mod  `json:"mods"`
	// Thresholds are the next item levels that open better tiers, lowest
	// first (at most three).
	Thresholds []Threshold `json:"thresholds,omitempty"`
	// Prefixes and Suffixes count the item's affixes of each side.
	Prefixes int `json:"prefixes"`
	Suffixes int `json:"suffixes"`
}

// block is one modifier of the advanced copy: its header and lines.
type block struct {
	kind                           string
	fractured, desecrated, crafted bool
	name                           string
	tier                           int
	lines                          []string
}

var (
	headerRE = regexp.MustCompile(`^\{\s*((?:(?:Desecrated|Crafted|Fractured|Vaal)\s+)*)(Prefix|Suffix|Implicit|Unique|Rune|Corruption\s+Enhancement|Enhancement)(?:\s+Modifier)?(?:\s+"([^"]+)")?(?:\s+\(Tier:\s*(\d+)\))?`)
	// rolledRE is a number with its range as the advanced copy writes it:
	// "44(42-49)", "-10(-12--8)".
	rolledRE  = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\((-?\d+(?:\.\d+)?)-(-?\d+(?:\.\d+)?)\)`)
	copyRange = regexp.MustCompile(`\((-?\d+(?:\.\d+)?)-(-?\d+(?:\.\d+)?)\)`)
	dataRange = regexp.MustCompile(`\((-?\d+(?:\.\d+)?)[—–](-?\d+(?:\.\d+)?)\)`)
	numberRE  = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
	noteRE    = regexp.MustCompile(`(?i)\s+\((?:fractured|crafted|desecrated|augmented|implicit|rune|enchant)\)$`)
	brRE      = regexp.MustCompile(`(?i)<br\s*/?\s*>`)
)

// blocks splits an advanced copy into its modifiers.
func blocks(raw string) []block {
	var out []block
	cur := -1
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if m := headerRE.FindStringSubmatch(line); m != nil {
			b := block{kind: strings.ToLower(strings.Fields(m[2])[0]), name: m[3]}
			if strings.HasPrefix(m[2], "Corruption") {
				b.kind = "corruption"
			} else if m[2] == "Enhancement" {
				b.kind = "enchant"
			}
			marks := strings.ToLower(m[1])
			b.fractured = strings.Contains(marks, "fractured")
			b.desecrated = strings.Contains(marks, "desecrated")
			b.crafted = strings.Contains(marks, "crafted")
			if m[4] != "" {
				b.tier, _ = strconv.Atoi(m[4])
			}
			out = append(out, b)
			cur = len(out) - 1
			continue
		}
		if cur < 0 {
			continue
		}
		if line == "" || strings.HasPrefix(line, "---") {
			cur = -1
			continue
		}
		// Reminder text in parentheses is not a modifier line.
		if strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
			continue
		}
		out[cur].lines = append(out[cur].lines, noteRE.ReplaceAllString(line, ""))
	}
	return slices.DeleteFunc(out, func(b block) bool { return len(b.lines) == 0 })
}

// shape is a text with every number and range as "#": "41(39-42)% increased
// Energy Shield" and "(39—42)% increased Energy Shield" are the same shape.
func shape(text string) string {
	text = brRE.ReplaceAllString(text, "\n")
	text = rolledRE.ReplaceAllString(text, "#")
	text = dataRange.ReplaceAllString(text, "#")
	text = copyRange.ReplaceAllString(text, "#")
	text = numberRE.ReplaceAllString(text, "#")
	return strings.Join(strings.Fields(strings.ReplaceAll(text, "+#", "#")), " ")
}

func bareName(name string) string {
	return strings.Join(strings.Fields(strings.Trim(name, " -")), " ")
}

func (d *Data) koEntry(pageName string, row Row) []string {
	if e := d.ko.PageMods[pageName][row.SourceID]; len(e) > 0 {
		return e
	}
	return d.ko.Mods[row.SourceID]
}

var pools = map[string]bool{"normal": true, "desecrated": true, "essence": true, "perfect_essence": true, "marksman": true, "decay": true, "berserking": true, "chronomancy": true, "soul": true, "destruction": true}

// match finds the craft row of an affix block: by name and tier, then by
// name and wording, then by wording alone, preferring the pool the header's
// mark points to.
func (d *Data) match(pageName string, rows []Row, b block) (Row, bool) {
	side := map[string]string{"prefix": "Prefix", "suffix": "Suffix"}[b.kind]
	want := shape(strings.Join(b.lines, "\n"))
	name := bareName(b.name)
	var cands []Row
	for _, r := range rows {
		if r.Affix == side && pools[r.Pool] {
			cands = append(cands, r)
		}
	}
	sameShape := func(r Row) bool {
		if shape(r.Text) == want {
			return true
		}
		e := d.koEntry(pageName, r)
		return len(e) > 0 && shape(e[0]) == want
	}
	named := func(r Row) bool {
		if name == "" {
			return false
		}
		if bareName(r.Name) == name {
			return true
		}
		e := d.koEntry(pageName, r)
		return len(e) > 1 && bareName(e[1]) == name
	}
	preferred := []string{"normal"}
	switch {
	case b.desecrated:
		preferred = []string{"desecrated", "normal"}
	case b.crafted:
		preferred = []string{"essence", "perfect_essence"}
	}
	rank := func(r Row) int {
		if i := slices.Index(preferred, r.Pool); i >= 0 {
			return i
		}
		return 99
	}
	pick := func(keep func(Row) bool) (Row, bool) {
		var best Row
		found := false
		for _, r := range cands {
			if keep(r) && (!found || rank(r) < rank(best)) {
				best, found = r, true
			}
		}
		return best, found
	}
	for _, keep := range []func(Row) bool{
		func(r Row) bool { return named(r) && r.Tier == b.tier && sameShape(r) },
		func(r Row) bool { return named(r) && sameShape(r) },
		func(r Row) bool { return named(r) && r.Tier == b.tier },
		func(r Row) bool { return sameShape(r) && (b.tier == 0 || r.Tier == b.tier) },
		sameShape,
	} {
		if r, ok := pick(keep); ok {
			return r, true
		}
	}
	return Row{}, false
}

// family is the tiers of row's modifier family in its pool and side, best
// first.
func family(rows []Row, row Row) []Row {
	key := strings.Join(row.Families, "|")
	var out []Row
	for _, r := range rows {
		if r.Pool == row.Pool && r.Affix == row.Affix && strings.Join(r.Families, "|") == key && shape(r.Text) == shape(row.Text) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tier < out[j].Tier })
	return out
}

func pct(v, lo, hi float64) float64 {
	if hi == lo {
		return 100
	}
	p := (v - lo) / (hi - lo) * 100
	return math.Round(min(100, max(0, p))*10) / 10
}

// lineRolls are the numbers of a copied line that carry their range.
func lineRolls(line string) []Roll {
	var out []Roll
	for _, m := range rolledRE.FindAllStringSubmatch(line, -1) {
		v, _ := strconv.ParseFloat(m[1], 64)
		lo, _ := strconv.ParseFloat(m[2], 64)
		hi, _ := strconv.ParseFloat(m[3], 64)
		out = append(out, Roll{Value: v, Min: lo, Max: hi, Pct: pct(v, lo, hi)})
	}
	return out
}

// rowRolls are a block's numbers against the craft row's ranges, for a
// copy without ranges (a simple copy, or a line left untranslated).
func rowRolls(lines []string, row Row) []Roll {
	var values []float64
	for _, line := range lines {
		for _, n := range numberRE.FindAllString(copyRange.ReplaceAllString(line, ""), -1) {
			v, _ := strconv.ParseFloat(n, 64)
			values = append(values, v)
		}
	}
	if len(values) != len(row.Ranges) {
		return nil
	}
	out := make([]Roll, len(values))
	for i, v := range values {
		r := row.Ranges[i]
		out[i] = Roll{Value: v, Min: r.Min, Max: r.Max, Pct: pct(v, r.Min, r.Max)}
	}
	return out
}

func meanPct(rolls []Roll) float64 {
	if len(rolls) == 0 {
		return -1
	}
	sum := 0.0
	for _, r := range rolls {
		sum += r.Pct
	}
	return math.Round(sum/float64(len(rolls))*10) / 10
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// koreanText writes a Korean template ("생명력 최대치 +(85—99)") with the
// item's numbers, each range by the English row's range it has the numbers
// of: a translation may order its ranges differently.
func koreanText(template string, row Row, rolls []Roll) string {
	used := map[int]bool{}
	out := dataRange.ReplaceAllStringFunc(template, func(m string) string {
		sub := dataRange.FindStringSubmatch(m)
		lo, _ := strconv.ParseFloat(sub[1], 64)
		hi, _ := strconv.ParseFloat(sub[2], 64)
		for i, r := range row.Ranges {
			if !used[i] && r.Min == lo && r.Max == hi && i < len(rolls) {
				used[i] = true
				return formatNumber(rolls[i].Value)
			}
		}
		return m
	})
	return brRE.ReplaceAllString(out, "\n")
}

// Analyze reads item's modifiers. An item without a craft page (a unique,
// a flask, a map) still gets its lines and rolls, without tiers.
func (d *Data) Analyze(item overlay.Item) (Info, error) {
	if err := d.load(); err != nil {
		return Info{}, err
	}
	info := Info{Class: item.Class, Base: item.BaseType, Rarity: item.Rarity, ItemLevel: item.ItemLevel,
		ClassKo: d.ko.Classes[item.Class], BaseKo: d.ko.Bases[item.BaseType], Mods: []Mod{}}
	pageName, guessed := d.pageFor(item)
	var rows []Row
	if pageName != "" {
		var err error
		if rows, err = d.page(pageName); err != nil {
			return Info{}, fmt.Errorf("iteminfo: %s: %w", pageName, err)
		}
		info.Page, info.Guessed = pageName, guessed
	}
	display := displayLines(item)
	unlock := map[int]int{}
	for _, b := range blocks(item.Raw) {
		m := Mod{Kind: b.kind, Fractured: b.fractured, Desecrated: b.desecrated, Crafted: b.crafted,
			Name: b.name, Tier: b.tier, Text: strings.Join(b.lines, "\n")}
		switch b.kind {
		case "prefix":
			info.Prefixes++
		case "suffix":
			info.Suffixes++
		}
		for _, line := range b.lines {
			m.Rolls = append(m.Rolls, lineRolls(line)...)
		}
		if row, ok := d.match(pageName, rows, b); ok && (b.kind == "prefix" || b.kind == "suffix") {
			m.Matched = true
			if m.Tier == 0 {
				m.Tier = row.Tier
			}
			if len(m.Rolls) == 0 {
				m.Rolls = rowRolls(b.lines, row)
			}
			if e := d.koEntry(pageName, row); len(e) > 0 {
				m.TextKo = koreanText(e[0], row, rollsInRowOrder(m.Rolls, row))
				if len(e) > 1 {
					m.NameKo = bareName(e[1])
				}
			}
			fam := family(rows, row)
			m.Tiers = len(fam)
			if len(fam) > 0 {
				m.TopLevel = fam[0].Level
			}
			for _, r := range fam {
				if item.ItemLevel <= 0 || r.Level <= item.ItemLevel {
					if m.BestTier == 0 || r.Tier < m.BestTier {
						m.BestTier = r.Tier
					}
				}
				if r.Tier == m.Tier-1 {
					m.NextLevel = r.Level
				}
			}
			// The lowest level above the item's that opens a tier better
			// than the best one its level allows now.
			if item.ItemLevel > 0 && m.BestTier > 0 {
				if lv, ok := unlockOf(fam, m.BestTier, item.ItemLevel); ok {
					unlock[lv]++
				}
			}
			m.Top = m.Tier == 1 || (m.BestTier > 0 && m.Tier <= m.BestTier)
		}
		if m.TextKo == "" {
			m.TextKo = koreanLines(b.lines, display)
		}
		if bareName(m.Name) != "" && m.NameKo == "" && hasHangul(m.Name) {
			m.NameKo, m.Name = bareName(m.Name), ""
		}
		m.Pct = meanPct(m.Rolls)
		info.Mods = append(info.Mods, m)
	}
	for lv, n := range unlock {
		info.Thresholds = append(info.Thresholds, Threshold{Level: lv, Mods: n})
	}
	sort.Slice(info.Thresholds, func(i, j int) bool { return info.Thresholds[i].Level < info.Thresholds[j].Level })
	if len(info.Thresholds) > 3 {
		info.Thresholds = info.Thresholds[:3]
	}
	return info, nil
}

// unlockOf is the lowest item level above level at which family fam has a
// tier better than tier.
func unlockOf(fam []Row, tier, level int) (int, bool) {
	best := 0
	for _, r := range fam {
		if r.Tier < tier && r.Level > level && (best == 0 || r.Level < best) {
			best = r.Level
		}
	}
	return best, best > 0
}

// rollsInRowOrder lines the rolls up with the row's ranges: the copy's
// numbers come in the English row's order already, so only the count is
// checked.
func rollsInRowOrder(rolls []Roll, row Row) []Roll {
	if len(rolls) != len(row.Ranges) {
		return nil
	}
	return rolls
}

func (d *Data) pageFor(item overlay.Item) (string, bool) {
	if strings.EqualFold(item.Rarity, "unique") {
		return "", false
	}
	for _, c := range d.classes.Classes {
		if c.ItemClass != item.Class || len(c.Variants) == 0 {
			continue
		}
		if p, ok := d.classes.Bases[item.BaseType]; ok {
			for _, v := range c.Variants {
				if v.Page == p {
					return p, false
				}
			}
		}
		return c.Variants[0].Page, len(c.Variants) > 1
	}
	return "", false
}

// displayLines maps a parsed line's English shape to the line as the game
// wrote it (an item copied from the Korean client).
func displayLines(item overlay.Item) map[string]string {
	out := map[string]string{}
	for _, m := range item.Mods {
		if m.Display == "" || m.Type == "pseudo" {
			continue
		}
		en := strings.Split(m.Text, "\n")
		ko := strings.Split(m.Display, "\n")
		if len(en) != len(ko) {
			continue
		}
		for i := range en {
			out[shape(en[i])] = ko[i]
		}
	}
	return out
}

func koreanLines(lines []string, display map[string]string) string {
	var out []string
	for _, line := range lines {
		if hasHangul(line) {
			out = append(out, copyRange.ReplaceAllString(line, ""))
			continue
		}
		ko, ok := display[shape(line)]
		if !ok {
			return ""
		}
		out = append(out, ko)
	}
	return strings.Join(out, "\n")
}

func hasHangul(s string) bool {
	for _, r := range s {
		if r >= 0xAC00 && r <= 0xD7A3 {
			return true
		}
	}
	return false
}
