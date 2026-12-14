package guides

import (
	_ "embed"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"poe2filter/docs/ko"
	"poe2filter/internal/datapack"
)

// Patch-note filters. Lines are tagged from their wording alone; there is no
// list of what each change does, so the tags are a guess that the filter
// chips make quick to check.
//
//   - Section headings and lines under "Bug Fixes" / "버그 수정" get no tag.
//   - new ("신규"): "added", "new", "introduced"; "추가했습니다",
//     "추가되었습니다", "새로운", "신규".
//   - buff ("상향") and nerf ("하향"): a line saying a value went up
//     ("increased", "raised", "buffed", "N% more", "증가", "늘어", "상향",
//     "높아", "강화") is a buff, and one saying a value went down
//     ("reduced", "decreased", "lowered", "N% less", "감소", "줄어", "하향",
//     "낮아", "약화") is a nerf; "more"/"less" count only after a number. When the
//     value is a cost, a cooldown, a reservation, a requirement or damage
//     taken ("cooldown", "cost", "재사용 대기시간", "비용", "소모", "예약",
//     "받는 피해", "요구"), the direction flips. Numbers compared in
//     "from X to Y", "(previously X)", "(변경 전: X)", "X에서 Y(으)로"
//     decide before words.
//     "no longer" / "더 이상 ... 않" alone reads as a change.
//   - change ("변경"): "changed", "now", "reworked", "replaced", "변경",
//     "이제", "대체", "개편", when the line is neither a buff nor a nerf.
const (
	TagBuff   = "buff"
	TagNerf   = "nerf"
	TagChange = "change"
	TagNew    = "new"
)

var (
	fixSectionRE = regexp.MustCompile(`(?i)bug ?fix|버그 수정|버그수정`)
	fixLineRE    = regexp.MustCompile(`(?i)^fixed (a|an|the|some|several|multiple|\d+)\b|bug where|버그를 수정|문제를 수정|오류를 수정|수정했습니다\.?$`)

	newRE    = regexp.MustCompile(`(?i)\badded\b|\bnew\b|\bintroduced\b|추가했습니다|추가되었습니다|추가됩니다|추가합니다|새로운|신규`)
	changeRE = regexp.MustCompile(`(?i)\bchanged?\b|\bnow\b|\breworked\b|\breplaced\b|\bredesigned\b|\bno longer\b|변경|이제|대체|개편|재설계|더 이상`)
	upRE     = regexp.MustCompile(`(?i)\bincreased?\b|\braised\b|\bbuffed\b|증가|늘어|늘렸|상향|높아|높였|강화|향상`)
	downRE   = regexp.MustCompile(`(?i)\breduced?\b|\bdecreased?\b|\blowered\b|\bnerfed\b|감소|줄어|줄였|하향|낮아|낮췄|약화`)
	// Comparatives count only next to a number ("20% more Damage"): alone
	// they are as often plain description ("for more information").
	upNumRE   = regexp.MustCompile(`(?i)\d%?\s+(?:more|higher|greater)\b|\b(?:more|higher|greater) than before\b|\bimproved\b`)
	downNumRE = regexp.MustCompile(`(?i)\d%?\s+(?:less|lower|fewer)\b|\b(?:less|lower|fewer) than before\b`)
	costRE    = regexp.MustCompile(`(?i)cooldown|\bcost|reservation|requirement|damage taken|penalty|재사용 대기시간|재사용 대기 시간|비용|소모|예약|받는 피해|요구|불이익|페널티|패널티`)

	// Number pairs: "from 10 to 15", "(previously 10)", "(was 10)", "10에서 15(으)로", "10 -> 15".
	fromToRE   = regexp.MustCompile(`(?i)from (\d+(?:\.\d+)?)%?\s+to (\d+(?:\.\d+)?)`)
	prevRE     = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)%?[^()\d]{0,40}\((?:previously|was|from) \+?(\d+(?:\.\d+)?)(?:\s*[-–~]\s*(\d+(?:\.\d+)?))?`)
	koFromToRE = regexp.MustCompile(`(\d+(?:\.\d+)?)%?\s*에서\s*(\d+(?:\.\d+)?)%?\s*(?:으로|로)`)
	arrowRE    = regexp.MustCompile(`(\d+(?:\.\d+)?)%?\s*(?:->|→)\s*(\d+(?:\.\d+)?)`)
	koPrevRE   = regexp.MustCompile(`(\d+(?:\.\d+)?)%?[^()\d]{0,40}\((?:기존|변경 전)\s*:?\s*\+?(\d+(?:\.\d+)?)(?:\s*[-–~]\s*(\d+(?:\.\d+)?))?`)
	// "Mana Cost Efficiency" grows like a bonus, not like a cost.
	efficiencyRE = regexp.MustCompile(`(?i)cost efficiency|비용 효율`)
)

// Classify tags a patch-note line.
func Classify(line PatchLine) []string {
	if line.Kind == "heading" || fixSectionRE.MatchString(line.Section) || fixLineRE.MatchString(line.Text) {
		return nil
	}
	text := line.Text
	var tags []string
	if newRE.MatchString(text) {
		tags = append(tags, TagNew)
	}
	dir := direction(text)
	switch {
	case dir > 0:
		tags = append(tags, TagBuff)
	case dir < 0:
		tags = append(tags, TagNerf)
	case changeRE.MatchString(text):
		tags = append(tags, TagChange)
	}
	return tags
}

// direction is +1 when the line makes something stronger, -1 weaker, 0
// unknown.
func direction(text string) int {
	sign := 1
	if costRE.MatchString(text) && !efficiencyRE.MatchString(text) {
		sign = -1
	}
	if d := numberDirection(text); d != 0 {
		return d * sign
	}
	up := upRE.MatchString(text) || upNumRE.MatchString(text)
	down := downRE.MatchString(text) || downNumRE.MatchString(text)
	switch {
	case up && !down:
		return sign
	case down && !up:
		return -sign
	}
	return 0
}

func numberDirection(text string) int {
	cmp := func(before, after string) int {
		a, err1 := strconv.ParseFloat(before, 64)
		b, err2 := strconv.ParseFloat(after, 64)
		switch {
		case err1 != nil || err2 != nil || a == b:
			return 0
		case b > a:
			return 1
		}
		return -1
	}
	for _, re := range []*regexp.Regexp{fromToRE, koFromToRE, arrowRE} {
		if m := re.FindStringSubmatch(text); m != nil {
			return cmp(m[1], m[2])
		}
	}
	for _, re := range []*regexp.Regexp{prevRE, koPrevRE} {
		if m := re.FindStringSubmatch(text); m != nil {
			// Now m[1] (the upper end of a range just before the bracket),
			// previously m[2] or the upper end m[3] of "previously 764-3067".
			prev := m[2]
			if m[3] != "" {
				prev = m[3]
			}
			return cmp(prev, m[1])
		}
	}
	return 0
}

// GemRef is a gem a patch-note line names, for its info card.
type GemRef struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`   // as the line writes it
	NameKO  string `json:"nameKo"` // Korean name
	NameEN  string `json:"nameEn"` // English name
	Support bool   `json:"support"`
}

// GemMatcher finds gem names in lines.
type GemMatcher struct {
	names []gemName // longest first
}

type gemName struct {
	kind    string
	text    string
	ko, en  string
	support bool
	latin   bool
}

//go:embed passive_names.json
var passiveNames []byte

// NewGemMatcher indexes gem names: english maps each Korean name to its
// English name; support holds the support gems' names in both languages.
// Short names are left out: "Rage" or "분노" would match ordinary words.
func NewGemMatcher(english map[string]string, support map[string]bool) *GemMatcher {
	return newMatcher(english, support, nil, nil)
}

func guideMatcher(english map[string]string, support map[string]bool) *GemMatcher {
	var passives map[string]string
	if err := datapack.Decode("internal/guides/passive_names.json", passiveNames, &passives); err != nil {
		panic(err)
	}
	// A Korean name two English items share (the Korean client writes
	// Ashbark Talisman and Cinderbark Talisman alike) links to neither:
	// picking one would differ from start to start.
	byKorean := map[string][]string{}
	for en, it := range glossary.Load().Items {
		if it.Group != "gem" {
			byKorean[it.KO] = append(byKorean[it.KO], en)
		}
	}
	items := map[string]string{}
	var shared [][2]string // English name, Korean name
	for ko, names := range byKorean {
		if len(names) == 1 {
			items[ko] = names[0]
			continue
		}
		for _, en := range names {
			shared = append(shared, [2]string{en, ko})
		}
	}
	m := newMatcher(english, support, items, passives)
	// Their English names are told apart and still link.
	seen := map[string]bool{}
	for _, n := range m.names {
		seen[n.text] = true
	}
	for _, s := range shared {
		if en := s[0]; !seen[en] && utf8.RuneCountInString(en) >= 6 {
			seen[en] = true
			m.names = append(m.names, gemName{kind: "item", text: en, ko: s[1], en: en, latin: true})
		}
	}
	sortNames(m.names)
	return m
}

func newMatcher(english map[string]string, support map[string]bool, items, passives map[string]string) *GemMatcher {
	m := &GemMatcher{}
	seen := map[string]bool{}
	add := func(text, ko, en, kind string) {
		latin := isLatin(text)
		n := utf8.RuneCountInString(text)
		if seen[text] || (latin && n < 6) || (!latin && n < 3) {
			return
		}
		seen[text] = true
		m.names = append(m.names, gemName{kind: kind, text: text, ko: ko, en: en, support: support[ko] || support[en], latin: latin})
	}
	for i, names := range []map[string]string{english, items, passives} {
		kind := []string{"gem", "item", "passive"}[i]
		for ko, en := range names {
			add(ko, ko, en, kind)
			add(en, ko, en, kind)
		}
	}
	sortNames(m.names)
	return m
}

// sortNames puts the longest name first, so it is the one found.
func sortNames(names []gemName) {
	sort.Slice(names, func(i, j int) bool {
		if len(names[i].text) != len(names[j].text) {
			return len(names[i].text) > len(names[j].text)
		}
		return names[i].text < names[j].text
	})
}

func isLatin(s string) bool {
	for _, r := range s {
		if r > unicode.MaxLatin1 && unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// maxRefs keeps a long line from listing every gem of a table.
const maxRefs = 4

// Find returns the gems a line names in the order it names them. Longer
// names are matched first, without overlaps; English names must stand as
// whole words.
func (m *GemMatcher) Find(text string) []GemRef {
	if m == nil {
		return nil
	}
	type found struct {
		at  int
		ref GemRef
	}
	var hits []found
	taken := make([]bool, len(text))
	for _, g := range m.names {
		from := 0
		for from < len(text) {
			i := strings.Index(text[from:], g.text)
			if i < 0 {
				break
			}
			i += from
			end := i + len(g.text)
			from = end
			if overlaps(taken, i, end) || (g.latin && !wordBounded(text, i, end)) {
				continue
			}
			for k := i; k < end; k++ {
				taken[k] = true
			}
			hits = append(hits, found{i, GemRef{Kind: g.kind, Name: g.text, NameKO: g.ko, NameEN: g.en, Support: g.support}})
			break
		}
		if len(hits) >= maxRefs {
			break
		}
	}
	// In the order the line names them.
	sort.Slice(hits, func(i, j int) bool { return hits[i].at < hits[j].at })
	refs := make([]GemRef, len(hits))
	for i, h := range hits {
		refs[i] = h.ref
	}
	return refs
}

func overlaps(taken []bool, from, to int) bool {
	for k := from; k < to; k++ {
		if taken[k] {
			return true
		}
	}
	return false
}

func wordBounded(text string, from, to int) bool {
	if from > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:from])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	if to < len(text) {
		r, _ := utf8.DecodeRuneInString(text[to:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// Annotate tags each line and finds the gems it names.
func Annotate(lines []PatchLine, gems *GemMatcher) []PatchLine {
	for i := range lines {
		if lines[i].Kind == "image" {
			continue
		}
		lines[i].Tags = Classify(lines[i])
		if lines[i].Kind != "heading" {
			lines[i].Refs = gems.Find(lines[i].Text)
		}
	}
	return lines
}
