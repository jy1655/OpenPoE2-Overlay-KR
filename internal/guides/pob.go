// Package guides holds the Patch notes and Build guide tabs: official patch
// notes fetched from the Kakao and international sites, and Path of Building
// builds read from an export code, a share link or a saved XML file.
package guides

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"poe2filter/docs/ko"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// maxBuildXML bounds a decoded build; real builds are well under 2 MB.
const maxBuildXML = 32 << 20

// DecodePoBCode turns a Path of Building export code (URL-safe base64 of a
// zlib-compressed XML) into the XML.
func DecodePoBCode(code string) ([]byte, error) {
	code = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, code)
	if code == "" {
		return nil, errors.New("empty code")
	}
	// Export codes use the URL alphabet; older ones and hand-made copies may
	// use the standard one, with or without padding.
	norm := strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimRight(code, "="))
	raw, err := base64.RawURLEncoding.DecodeString(norm)
	if err != nil {
		return nil, fmt.Errorf("not a Path of Building code: %w", err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("not a Path of Building code: %w", err)
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, maxBuildXML+1))
	if err != nil {
		return nil, fmt.Errorf("not a Path of Building code: %w", err)
	}
	if len(out) > maxBuildXML {
		return nil, errors.New("build is too large")
	}
	return out, nil
}

// Gem is one gem of a skill group.
type Gem struct {
	Name    string `json:"name"`    // English (PoB's nameSpec)
	NameKO  string `json:"nameKo"`  // Korean when the gem table has it
	Level   int    `json:"level"`   // gem level
	Quality int    `json:"quality"` // gem quality
	Support bool   `json:"support"`
	Enabled bool   `json:"enabled"`
}

// SkillGroup is a socket group: a skill and its supports.
type SkillGroup struct {
	Label   string `json:"label"`
	Slot    string `json:"slot"`
	Enabled bool   `json:"enabled"`
	Gems    []Gem  `json:"gems"`
}

// Item is an item of an item set.
type Item struct {
	Slot        string       `json:"slot"`
	Rarity      string       `json:"rarity"` // NORMAL, MAGIC, RARE, UNIQUE
	Name        string       `json:"name"`   // unique or rare name (English)
	Base        string       `json:"base"`   // base type (English)
	NameKO      string       `json:"nameKo"` // unique name in Korean, when known
	BaseKO      string       `json:"baseKo"` // base type in Korean, when known
	ModPatterns []ModPattern `json:"modPatterns"`
	Mods        []string     `json:"mods"` // implicit and explicit lines (English)
}

type ModPattern struct {
	EN string `json:"en"`
	KO string `json:"ko"`
}

var modRoll = regexp.MustCompile(`[+-]?(?:\(\d+(?:\.\d+)?-\d+(?:\.\d+)?\)|\d+(?:\.\d+)?)`)

func modifierPattern(mod string) ModPattern {
	en := modRoll.ReplaceAllString(mod, "#")
	stats := glossary.Load().Stats
	ko := stats[en].KO
	if ko == "" {
		ko = stats["+"+en].KO
	}
	return ModPattern{en, ko}
}

// Variant is one of the build's stages: a skill set, an item set and a tree
// that share a title ("Lv 1-12", "Act 2", "Endgame"). A build without sets
// has one variant.
type Variant struct {
	Title    string       `json:"title"`
	Skills   []SkillGroup `json:"skills"`
	Items    []Item       `json:"items"`
	Tree     string       `json:"tree"` // the passive tree's title, when one matches
	MinLevel int          `json:"minLevel"`
	MaxLevel int          `json:"maxLevel"` // 0 = no upper bound known
	Active   bool         `json:"active"`   // the set PoB had open
}

// Build is what the Build guide tab shows.
type Build struct {
	AtlasInput string    `json:"atlasInput"`
	Name       string    `json:"name"`
	Game       string    `json:"game"` // "poe2" or "poe1"
	Class      string    `json:"class"`
	Ascendancy string    `json:"ascendancy"`
	Level      int       `json:"level"`
	Notes      string    `json:"notes"`
	Variants   []Variant `json:"variants"`
}

// --- XML shape -------------------------------------------------------------

type xmlGem struct {
	NameSpec string `xml:"nameSpec,attr"`
	SkillID  string `xml:"skillId,attr"`
	GemID    string `xml:"gemId,attr"`
	Level    string `xml:"level,attr"`
	Quality  string `xml:"quality,attr"`
	Enabled  string `xml:"enabled,attr"`
}

type xmlSkill struct {
	Label   string   `xml:"label,attr"`
	Slot    string   `xml:"slot,attr"`
	Enabled string   `xml:"enabled,attr"`
	Gems    []xmlGem `xml:"Gem"`
}

type xmlSkillSet struct {
	ID     string     `xml:"id,attr"`
	Title  string     `xml:"title,attr"`
	Skills []xmlSkill `xml:"Skill"`
}

type xmlSlot struct {
	Name   string `xml:"name,attr"`
	ItemID string `xml:"itemId,attr"`
}

type xmlItemSet struct {
	ID    string    `xml:"id,attr"`
	Title string    `xml:"title,attr"`
	Slots []xmlSlot `xml:"Slot"`
}

type xmlItem struct {
	ID   string `xml:"id,attr"`
	Text string `xml:",chardata"`
}

var atlasNoteURL = regexp.MustCompile(`https://poe2db\.tw/(?:[a-z]+/)?atlas-skill-tree/[A-Za-z0-9_-]+=*`)

type xmlSpec struct {
	ID    int    `xml:"id,attr"`
	URL   string `xml:"URL"`
	Nodes string `xml:"nodes,attr"`
	Title string `xml:"title,attr"`
}

type xmlBuildDoc struct {
	XMLName xml.Name
	Build   struct {
		Level      string `xml:"level,attr"`
		ClassName  string `xml:"className,attr"`
		Ascendancy string `xml:"ascendClassName,attr"`
	} `xml:"Build"`
	Atlas struct {
		URL    string    `xml:"URL"`
		Nodes  string    `xml:"nodes,attr"`
		Specs  []xmlSpec `xml:"Spec"`
		Active int       `xml:"activeSpec,attr"`
	} `xml:"AtlasTree"`
	Notes  string `xml:"Notes"`
	Skills struct {
		Active string        `xml:"activeSkillSet,attr"`
		Sets   []xmlSkillSet `xml:"SkillSet"`
		Loose  []xmlSkill    `xml:"Skill"` // builds from before skill sets
	} `xml:"Skills"`
	Items struct {
		Active string       `xml:"activeItemSet,attr"`
		Items  []xmlItem    `xml:"Item"`
		Sets   []xmlItemSet `xml:"ItemSet"`
		Loose  []xmlSlot    `xml:"Slot"` // builds from before item sets
	} `xml:"Items"`
	Tree struct {
		Active string    `xml:"activeSpec,attr"`
		Specs  []xmlSpec `xml:"Spec"`
	} `xml:"Tree"`
}

// Namer gives Korean names of English gem and item names, "" when it has
// none; a nil Namer leaves them empty.
type Namer interface {
	Gem(english string) string
	Item(english string) string
}

// ParseBuild reads a Path of Building XML.
func ParseBuild(data []byte, names Namer) (*Build, error) {
	var doc xmlBuildDoc
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not a Path of Building build: %w", err)
	}
	switch doc.XMLName.Local {
	case "PathOfBuilding2", "PathOfBuilding":
	default:
		return nil, errors.New("not a Path of Building build")
	}
	b := &Build{
		Game:       "poe2",
		Class:      doc.Build.ClassName,
		Ascendancy: doc.Build.Ascendancy,
		Level:      atoi(doc.Build.Level),
		Notes:      strings.TrimSpace(doc.Notes),
	}
	if doc.XMLName.Local == "PathOfBuilding" {
		b.Game = "poe1"
	}
	if b.Ascendancy == "None" {
		b.Ascendancy = ""
	}
	b.Name = buildName(b)
	if b.Game == "poe2" {
		spec := xmlSpec{URL: doc.Atlas.URL, Nodes: doc.Atlas.Nodes}
		if len(doc.Atlas.Specs) > 0 {
			spec = doc.Atlas.Specs[0]
			for _, candidate := range doc.Atlas.Specs {
				if doc.Atlas.Active != 0 && candidate.ID == doc.Atlas.Active {
					spec = candidate
					break
				}
			}
		}
		b.AtlasInput = strings.TrimSpace(spec.URL)
		if b.AtlasInput == "" && spec.Nodes != "" {
			b.AtlasInput = "nodes:" + spec.Nodes
		}
		if b.AtlasInput == "" {
			for _, spec := range doc.Tree.Specs {
				if strings.Contains(spec.URL, "/atlas-skill-tree/") {
					b.AtlasInput = strings.TrimSpace(spec.URL)
					break
				}
			}
		}
	}

	if b.Game == "poe2" && b.AtlasInput == "" {
		b.AtlasInput = atlasNoteURL.FindString(b.Notes)
	}
	items := map[string]Item{}
	for _, it := range doc.Items.Items {
		items[strings.TrimSpace(it.ID)] = parseItemText(it.Text, names)
	}

	skillSets := doc.Skills.Sets
	if len(skillSets) == 0 && len(doc.Skills.Loose) > 0 {
		skillSets = []xmlSkillSet{{ID: "1", Skills: doc.Skills.Loose}}
	}
	itemSets := doc.Items.Sets
	if len(itemSets) == 0 && len(doc.Items.Loose) > 0 {
		itemSets = []xmlItemSet{{ID: "1", Slots: doc.Items.Loose}}
	}

	// Variants follow the skill sets' order; item sets and trees join by
	// title, then by position when the titles do not match at all.
	type stage struct {
		title  string
		skills *xmlSkillSet
		items  *xmlItemSet
		tree   string
		active bool
	}
	var stages []*stage
	byTitle := map[string]*stage{}
	add := func(title string) *stage {
		key := normTitle(title)
		if s, ok := byTitle[key]; ok && key != "" {
			return s
		}
		s := &stage{title: strings.TrimSpace(title)}
		stages = append(stages, s)
		if key != "" {
			byTitle[key] = s
		}
		return s
	}
	for i := range skillSets {
		s := add(skillSets[i].Title)
		if s.skills == nil {
			s.skills = &skillSets[i]
			s.active = s.active || skillSets[i].ID == doc.Skills.Active
		}
	}
	for i := range itemSets {
		key := normTitle(itemSets[i].Title)
		s, ok := byTitle[key]
		if !ok || key == "" {
			// Untitled or unmatched: the stage at the same position, else a
			// stage of its own.
			if key == "" && i < len(stages) && stages[i].items == nil {
				s = stages[i]
			} else {
				s = add(itemSets[i].Title)
			}
		}
		if s.items == nil {
			s.items = &itemSets[i]
		}
	}
	for i, spec := range doc.Tree.Specs {
		key := normTitle(spec.Title)
		if s, ok := byTitle[key]; ok && key != "" && s.tree == "" {
			s.tree = strings.TrimSpace(spec.Title)
		} else if key == "" && len(doc.Tree.Specs) == len(stages) && stages[i].tree == "" {
			stages[i].tree = "#" + strconv.Itoa(i+1)
		}
	}
	if len(stages) == 0 {
		stages = []*stage{{}}
	}

	for i, s := range stages {
		v := Variant{Title: s.title, Tree: s.tree, Active: s.active}
		if v.Title == "" && len(stages) > 1 {
			v.Title = "#" + strconv.Itoa(i+1)
		}
		if s.skills != nil {
			for _, sk := range s.skills.Skills {
				g := SkillGroup{Label: strings.TrimSpace(sk.Label), Slot: sk.Slot, Enabled: sk.Enabled != "false"}
				for _, xg := range sk.Gems {
					name := strings.TrimSpace(xg.NameSpec)
					if name == "" {
						name = gemNameFromID(xg.SkillID, xg.GemID)
					}
					if name == "" {
						continue
					}
					gem := Gem{
						Name:    name,
						Level:   atoi(xg.Level),
						Quality: atoi(xg.Quality),
						Support: strings.Contains(xg.GemID, "/SupportGem") || strings.HasPrefix(xg.SkillID, "Support"),
						Enabled: xg.Enabled != "false",
					}
					if names != nil {
						gem.NameKO = names.Gem(name)
					}
					g.Gems = append(g.Gems, gem)
				}
				if len(g.Gems) > 0 {
					v.Skills = append(v.Skills, g)
				}
			}
		}
		if s.items != nil {
			for _, slot := range s.items.Slots {
				id := strings.TrimSpace(slot.ItemID)
				if id == "" || id == "0" {
					continue
				}
				it, ok := items[id]
				if !ok {
					continue
				}
				it.Slot = slot.Name
				v.Items = append(v.Items, it)
			}
			sort.SliceStable(v.Items, func(a, b int) bool { return slotRank(v.Items[a].Slot) < slotRank(v.Items[b].Slot) })
		}
		v.MinLevel, v.MaxLevel = LevelRange(v.Title)
		b.Variants = append(b.Variants, v)
	}
	if !slices.ContainsFunc(b.Variants, func(v Variant) bool { return v.Active }) {
		b.Variants[0].Active = true
	}
	return b, nil
}

func buildName(b *Build) string {
	who := b.Ascendancy
	if who == "" {
		who = b.Class
	}
	if b.Level > 0 {
		return fmt.Sprintf("%s Lv %d", who, b.Level)
	}
	return who
}

func normTitle(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

var camelRE = regexp.MustCompile(`([a-z])([A-Z])`)

// gemNameFromID guesses a readable name from a skill id when nameSpec is
// missing ("SupportIceBitePlayer" -> "Ice Bite").
func gemNameFromID(skillID, gemID string) string {
	id := skillID
	if id == "" {
		id = gemID[strings.LastIndex(gemID, "/")+1:]
		id = strings.TrimPrefix(strings.TrimPrefix(id, "SkillGem"), "SupportGem")
	}
	id = strings.TrimSuffix(strings.TrimPrefix(id, "Support"), "Player")
	return camelRE.ReplaceAllString(id, "$1 $2")
}

// slotOrder is the order items are shown and searched in: the pieces that
// define a build first, charms and jewels last.
var slotOrder = []string{"Weapon 1", "Weapon 2", "Body Armour", "Helmet", "Gloves", "Boots", "Amulet", "Ring 1", "Ring 2", "Ring 3", "Belt", "Weapon 1 Swap", "Weapon 2 Swap", "Weapon 1 Set 3", "Weapon 2 Set 3"}

func slotRank(slot string) int {
	for i, s := range slotOrder {
		if s == slot {
			return i
		}
	}
	switch {
	case strings.HasPrefix(slot, "Flask"):
		return 50
	case strings.HasPrefix(slot, "Charm"):
		return 60
	case strings.Contains(slot, "Jewel"):
		return 70
	}
	return 40
}

var (
	braceTagRE   = regexp.MustCompile(`\{[^}]*\}`)
	rarityLineRE = regexp.MustCompile(`^Rarity:\s*(\w+)`)
	// itemFlagRE are the lines after the modifiers that are not modifiers.
	itemFlagRE = regexp.MustCompile(`^(Corrupted|Mirrored|Unidentified|Sanctified|Twice Corrupted|Split|Fractured Item|Synthesised Item|Foil Unique)$`)
	ofSuffixRE = regexp.MustCompile(` of .*$`)
)

// parseItemText reads PoB's item text: the rarity, the name lines (two for
// rare and unique items, one otherwise), properties, then "Implicits: N"
// and the modifiers.
func parseItemText(text string, names Namer) Item {
	var it Item
	var head []string
	wantHead, inMods := 1, false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if it.Rarity == "" {
			if m := rarityLineRE.FindStringSubmatch(line); m != nil {
				it.Rarity = strings.ToUpper(m[1])
				if it.Rarity == "RARE" || it.Rarity == "UNIQUE" {
					wantHead = 2
				}
				continue
			}
		}
		if len(head) < wantHead && !strings.Contains(line, ": ") {
			head = append(head, line)
			continue
		}
		if strings.HasPrefix(line, "Implicits:") {
			inMods = true
			continue
		}
		if !inMods || itemFlagRE.MatchString(line) {
			continue
		}
		if mod := strings.TrimSpace(braceTagRE.ReplaceAllString(line, "")); mod != "" {
			it.Mods = append(it.Mods, mod)
			it.ModPatterns = append(it.ModPatterns, modifierPattern(mod))
		}
	}
	switch {
	case len(head) >= 2:
		it.Name, it.Base = head[0], head[1]
	case len(head) == 1 && it.Rarity == "MAGIC":
		it.Name = head[0]
		it.Base = magicBase(head[0], names)
	case len(head) == 1:
		it.Base = head[0]
	}
	if names != nil {
		if it.Rarity == "UNIQUE" {
			it.NameKO = names.Item(it.Name)
		}
		it.BaseKO = names.Item(it.Base)
	}
	return it
}

// magicBase finds the base type inside a magic item's name ("Analyst's
// Stone Charm of the Practitioner" -> "Stone Charm"): the suffix goes, then
// leading words until the tables know the rest. Without tables it is the
// name less its suffix.
func magicBase(name string, names Namer) string {
	rest := ofSuffixRE.ReplaceAllString(name, "")
	if names == nil {
		return rest
	}
	words := strings.Fields(rest)
	for i := range words {
		if cand := strings.Join(words[i:], " "); names.Item(cand) != "" {
			return cand
		}
	}
	return rest
}

// --- Levels -----------------------------------------------------------------

var (
	rangeRE  = regexp.MustCompile(`(?i)(?:^|[^\d.])(\d{1,3})\s*(?:-|~|–|—|to)\s*(\d{1,3})(?:[^\d.]|$)`)
	levelRE  = regexp.MustCompile(`(?i)(?:\blv\.?|\blvl\.?|\blevel|레벨|렙)\s*(\d{1,3})`)
	levelSfx = regexp.MustCompile(`(\d{1,3})\s*(?:레벨|렙|lv\b|lvl\b)`)
	leadNum  = regexp.MustCompile(`^\s*(\d{1,3})(?:\s|\+|-|$)`)
	actRE    = regexp.MustCompile(`(?i)\bact\s*(\d)(?:\s*[-~–]\s*(\d))?|(\d)\s*장`)
	mapsRE   = regexp.MustCompile(`(?i)\bearly maps\b|초반 맵|맵 초반|\bmaps?\b|지도|\bt\d{1,2}\b|\bwhite maps\b`)
	endRE    = regexp.MustCompile(`(?i)end ?game|엔드\s?게임|후반|\bred maps\b|\bpinnacle\b|\buber\b`)
)

// actLevels are the character levels each act is usually played at in the
// Path of Exile 2 campaign (rough: they guide a suggestion, not a rule).
var actLevels = map[int][2]int{1: {1, 15}, 2: {15, 28}, 3: {28, 40}, 4: {40, 52}, 5: {52, 60}, 6: {60, 66}}

// LevelRange reads the character levels a set title is meant for:
// "Lv 1-12", "12-17", "레벨 30", "30레벨", "Lvl 32 (Lab)", "61 Crit Swap",
// "Act 2", "Act 4-6", "3장", "Early Maps", "Endgame". The upper bound is 0
// when the title gives only a start.
func LevelRange(title string) (lo, hi int) {
	t := strings.TrimSpace(title)
	if t == "" {
		return 0, 0
	}
	if m := rangeRE.FindStringSubmatch(t); m != nil && !actRE.MatchString(t) {
		a, b := atoi(m[1]), atoi(m[2])
		if a >= 1 && b <= 100 && a <= b {
			return a, b
		}
	}
	for _, re := range []*regexp.Regexp{levelRE, levelSfx} {
		if m := re.FindStringSubmatch(t); m != nil {
			if n := atoi(m[1]); n >= 1 && n <= 100 {
				return n, 0
			}
		}
	}
	if m := actRE.FindStringSubmatch(t); m != nil {
		first := atoi(m[1])
		if first == 0 {
			first = atoi(m[3])
		}
		last := atoi(m[2])
		if last == 0 {
			last = first
		}
		if a, ok := actLevels[first]; ok {
			if b, ok := actLevels[last]; ok {
				return a[0], b[1]
			}
		}
	}
	if m := leadNum.FindStringSubmatch(t); m != nil {
		if n := atoi(m[1]); n >= 1 && n <= 100 {
			return n, 0
		}
	}
	if endRE.MatchString(t) {
		return 80, 0
	}
	if mapsRE.MatchString(t) {
		return 65, 0
	}
	return 0, 0
}

// MatchVariant picks the variant meant for a character level. A title
// with only a start ("레벨 30") lasts until the next variant's start. The
// variant whose range holds the level wins, the latest start first;
// otherwise the latest start at or below the level. It returns -1 when no
// title tells a level at or below it.
func MatchVariant(variants []Variant, level int) int {
	if level <= 0 {
		return -1
	}
	best, bestLo, bestFits := -1, -1, false
	for i, v := range variants {
		if v.MinLevel <= 0 || v.MinLevel > level {
			continue
		}
		hi := v.MaxLevel
		if hi == 0 {
			for _, w := range variants {
				if w.MinLevel > v.MinLevel && (hi == 0 || w.MinLevel-1 < hi) {
					hi = w.MinLevel - 1
				}
			}
		}
		fits := hi == 0 || level <= hi
		if best < 0 || (fits && !bestFits) || (fits == bestFits && v.MinLevel > bestLo) {
			best, bestLo, bestFits = i, v.MinLevel, fits
		}
	}
	return best
}
