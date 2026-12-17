package filter

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"

	"poe2filter/internal/prices"
)

// The game refuses a whole filter when one Class or BaseType value names
// nothing it knows. A patch that renames a class or a base therefore breaks
// every filter written before it, the base filter included, until a new one is
// published. game_names.json lists what the last such patch changed, taken
// from the game files of both versions; AdaptBase rewrites a base filter with
// it, so the filter the app writes loads in the meantime.

//go:embed game_names.json
var gameNamesJSON []byte

// GameNames holds the item class names of the game and the names its last
// big patch took away.
type GameNames struct {
	Source       string              `json:"source"`
	Classes      []string            `json:"classes"`
	ClassChanges map[string][]string `json:"class_changes"` // a class that is gone -> the classes its bases are in now
	BaseRenames  map[string]string   `json:"base_renames"`  // a base name that is gone -> the same base's new name
	BasesRemoved []string            `json:"bases_removed"` // a base name that is gone with nothing in its place

	classChanges map[string][]string // lowercase keys
	baseRenames  map[string]string
	basesRemoved map[string]bool
}

// ParseGameNames reads a game_names.json.
func ParseGameNames(raw []byte) (*GameNames, error) {
	g := &GameNames{}
	if err := json.Unmarshal(raw, g); err != nil {
		return nil, err
	}
	g.index()
	return g, nil
}

func (g *GameNames) index() {
	g.classChanges = make(map[string][]string, len(g.ClassChanges))
	for k, v := range g.ClassChanges {
		g.classChanges[strings.ToLower(k)] = v
	}
	g.baseRenames = make(map[string]string, len(g.BaseRenames))
	for k, v := range g.BaseRenames {
		g.baseRenames[strings.ToLower(k)] = v
	}
	g.basesRemoved = make(map[string]bool, len(g.BasesRemoved))
	for _, k := range g.BasesRemoved {
		g.basesRemoved[strings.ToLower(k)] = true
	}
}

var (
	builtInNamesOnce sync.Once
	builtInNames     *GameNames
)

// BuiltInGameNames returns the table shipped with the app. A table that
// cannot be read knows nothing, and then nothing is rewritten.
func BuiltInGameNames() *GameNames {
	builtInNamesOnce.Do(func() {
		g, err := ParseGameNames(gameNamesJSON)
		if err != nil {
			g = &GameNames{}
			g.index()
		}
		builtInNames = g
	})
	return builtInNames
}

// AddClasses adds the game's class names (lowercase) to classes and returns
// it. The base filter names only the classes its rules need; a class it never
// mentions is still one a rule may name.
func (g *GameNames) AddClasses(classes map[string]bool) map[string]bool {
	if classes == nil {
		classes = map[string]bool{}
	}
	for _, c := range g.Classes {
		classes[strings.ToLower(c)] = true
	}
	return classes
}

// DropGone removes the base names the game no longer has from bases
// (lowercase -> canonical) and returns how many it removed. A list gathered
// elsewhere (the trade site) can lag behind the game.
func (g *GameNames) DropGone(bases map[string]string) int {
	n := 0
	for k := range g.baseRenames {
		if _, ok := bases[k]; ok {
			delete(bases, k)
			n++
		}
	}
	for k := range g.basesRemoved {
		if _, ok := bases[k]; ok {
			delete(bases, k)
			n++
		}
	}
	return n
}

// Gone tells whether the game no longer has a base of this name.
func (g *GameNames) Gone(base string) bool {
	k := strings.ToLower(strings.TrimSpace(base))
	return g.baseRenames[k] != "" || g.basesRemoved[k]
}

// AdaptPrices returns the prices with renamed items under their new names.
// Prices gathered before a patch, here or by the scan servers, still carry
// the old ones; a price already there under the new name is kept instead.
func (g *GameNames) AdaptPrices(snap *prices.Snapshot) *prices.Snapshot {
	have, old := map[string]bool{}, false
	for _, c := range snap.Currency {
		have[strings.ToLower(c.Name)] = true
		if _, ok := g.baseRenames[strings.ToLower(c.Name)]; ok {
			old = true
		}
	}
	if !old {
		return snap
	}
	out := *snap
	out.Currency = make([]prices.CurrencyPrice, 0, len(snap.Currency))
	for _, c := range snap.Currency {
		if to, ok := g.baseRenames[strings.ToLower(c.Name)]; ok {
			if have[strings.ToLower(to)] {
				continue
			}
			c.Name = to
		}
		out.Currency = append(out.Currency, c)
	}
	return &out
}

// AdaptResult says what AdaptBase changed.
type AdaptResult struct {
	Changed []string // the old names it replaced or removed ("Class Shields"), sorted
	Dropped int      // rules left out because a condition kept no value
}

// A Class or BaseType condition, active or commented out (the base filter
// keeps its switched-off rules as comments, and the app reads those too).
var baseNameCond = regexp.MustCompile(`^(\s*#?\s*)(Class|BaseType)\b\s*(==|!=|!|=)?`)

// In any filter, not only NeverSink's: a rule's header may be indented, an
// Import line belongs to no rule, and a value needs quotes only when it has
// a space in it.
var (
	anyRuleStart = regexp.MustCompile(`^\s*(Show|Hide|Minimal)\b`)
	blockEnd     = regexp.MustCompile(`^\s*(Show|Hide|Minimal|Import)\b`)
	condValue    = regexp.MustCompile(`"([^"]*)"|[^\s"]+`)
)

// AdaptBase returns the base filter with the names the game no longer has
// brought up to date: a class that was split becomes the classes it was split
// into, a renamed base takes its new name, a removed base is left out of its
// list. Lines that name none of these come back untouched.
//
// An active rule whose condition keeps no value is left out entirely, as
// SelfCheck does (the condition alone cannot go: the rule would widen); a
// negated condition that keeps no value is dropped, which is what it meant.
func (g *GameNames) AdaptBase(text string) (string, AdaptResult) {
	var res AdaptResult
	if len(g.classChanges) == 0 && len(g.baseRenames) == 0 && len(g.basesRemoved) == 0 {
		return text, res
	}
	changed := map[string]bool{}
	// A byte order mark is not part of the first line's rule.
	body := strings.TrimPrefix(text, "\uFEFF")
	mark := text[:len(text)-len(body)]
	lines := strings.Split(body, "\n")
	drop := map[int]bool{} // index of a line to leave out
	var emptied []int      // active conditions that kept no value
	for i, line := range lines {
		m := baseNameCond.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		prefix, kind, op := m[1], m[2], m[3]
		// The values end where a trailing comment starts: a name quoted in
		// the comment is not one of them.
		from := len(m[0])
		end := commentStart(line, from)
		spans := condValue.FindAllStringSubmatchIndex(line[from:end], -1)
		if len(spans) == 0 {
			continue
		}
		var values []string
		seen := map[string]bool{}
		// written is how a value stands in the line: a kept one as it was.
		addAs := func(v, written string) {
			if k := strings.ToLower(v); !seen[k] {
				seen[k] = true
				values = append(values, written)
			}
		}
		add := func(v string) { addAs(v, `"`+v+`"`) }
		hit := false
		for _, s := range spans {
			written := line[from+s[0] : from+s[1]]
			v := written
			if s[2] >= 0 {
				v = line[from+s[2] : from+s[3]]
			}
			k := strings.ToLower(v)
			switch {
			case kind == "Class" && g.classChanges[k] != nil:
				for _, c := range g.classChanges[k] {
					add(c)
				}
			case kind == "BaseType" && g.baseRenames[k] != "":
				add(g.baseRenames[k])
			case kind == "BaseType" && g.basesRemoved[k]:
			default:
				addAs(v, written)
				continue
			}
			hit = true
			changed[kind+" "+v] = true
		}
		if !hit {
			continue
		}
		if len(values) == 0 {
			switch {
			case strings.Contains(prefix, "#"):
				// a switched-off rule: nothing reads it as a rule, leave it be
			case op == "!" || op == "!=":
				drop[i] = true
			default:
				emptied = append(emptied, i)
			}
			continue
		}
		first, last := from+spans[0][0], from+spans[len(spans)-1][1]
		lines[i] = line[:first] + strings.Join(values, " ") + line[last:]
	}
	for _, i := range emptied {
		start := i
		for start >= 0 && !anyRuleStart.MatchString(lines[start]) {
			start--
		}
		if start < 0 || drop[start] {
			continue
		}
		// The rule runs to the next one, blank lines included; the blank
		// lines and comments just above the next rule are that rule's.
		end := start + 1
		for end < len(lines) && !blockEnd.MatchString(lines[end]) {
			end++
		}
		for end > i+1 {
			if s := strings.TrimSpace(lines[end-1]); s != "" && !strings.HasPrefix(s, "#") {
				break
			}
			end--
		}
		for j := start; j < end; j++ {
			drop[j] = true
		}
		res.Dropped++
	}
	if len(changed) == 0 {
		return text, res
	}
	for v := range changed {
		res.Changed = append(res.Changed, v)
	}
	sort.Strings(res.Changed)
	if len(drop) > 0 {
		kept := lines[:0]
		for i, line := range lines {
			if !drop[i] {
				kept = append(kept, line)
			}
		}
		lines = kept
	}
	return mark + strings.Join(lines, "\n"), res
}

// commentStart is where a line's trailing comment starts, looking from
// index from on: the first # outside a quoted value, or the line's end.
func commentStart(line string, from int) int {
	quoted := false
	for i := from; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case '#':
			if !quoted {
				return i
			}
		}
	}
	return len(line)
}
