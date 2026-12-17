package filter

import (
	"regexp"
	"strconv"
	"strings"
)

// Rules of the base filter whose look can be changed. The rules stay where
// NeverSink put them, with their own conditions: only their style lines are
// rewritten (RestyleBase), and only in a group whose look, sound, volume or
// label size was chosen. A rule the strictness hides stays hidden.
const (
	GroupNSUniqueT1      = "ns_unique_t1"
	GroupNSUniqueT2      = "ns_unique_t2"
	GroupNSUniqueLow     = "ns_unique_low"
	GroupNSUniqueUnknown = "ns_unique_unknown"
)

// nsUniqueTiers maps NeverSink's unique rules ("$type->uniques $tier->t3") to
// the groups. "restex" is its last unique rule: the bases on none of its lists.
// The first tier of a group gives the group's default look.
var nsUniqueTiers = []struct{ tier, group string }{
	{"t1", GroupNSUniqueT1},
	{"t2", GroupNSUniqueT2},
	{"sekhemaring", GroupNSUniqueT2},
	{"earlyleague", GroupNSUniqueLow},
	{"t3", GroupNSUniqueLow},
	{"t3boss", GroupNSUniqueLow},
	{"hideable", GroupNSUniqueLow},
	{"loreweaverecipe", GroupNSUniqueLow},
	{"corrupteduniques", GroupNSUniqueLow},
	{"vaaltypeuniques", GroupNSUniqueLow},
	{"restex", GroupNSUniqueUnknown},
}

var nsUniqueRule = regexp.MustCompile(`^Show\s+#.*\$type->uniques\s+\$tier->([a-z0-9]+)(?:\s|$)`)

// nsGroupOf is the group of a base filter rule, from its "Show # …" line, and
// its place in nsUniqueTiers; "" for every other line.
func nsGroupOf(line string) (group string, order int) {
	m := nsUniqueRule.FindStringSubmatch(line)
	if m == nil {
		return "", 0
	}
	for i, t := range nsUniqueTiers {
		if t.tier == m[1] {
			return t.group, i
		}
	}
	return "", 0
}

// restyled says whether the player chose anything for a group's look.
func (c Config) restyled(group string, ns map[string]Theme) bool {
	_, themed := c.Palette(group, ns)
	return themed || c.Sound(group) != SoundDefault || c.Volume(group) > 0 || c.FontSize(group) > 0
}

// readStyle collects a rule's style from its lines. rest are its other lines,
// as they were.
func readStyle(lines []string) (st *style, rest []string) {
	st = &style{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) == 0 {
			rest = append(rest, line)
			continue
		}
		args := strings.Join(f[1:], " ")
		switch f[0] {
		case "SetFontSize":
			st.font, _ = strconv.Atoi(args)
		case "SetTextColor":
			st.text = args
		case "SetBorderColor":
			st.border = args
		case "SetBackgroundColor":
			st.bg = args
		case "PlayEffect":
			st.beam = args
		case "MinimapIcon":
			st.icon = args
		case "PlayAlertSound":
			if len(f) > 1 {
				st.sound = f[1]
			}
			if len(f) > 2 {
				st.volume, _ = strconv.Atoi(f[2])
			}
		case "CustomAlertSound":
			if q := quotedValues(line); len(q) > 0 {
				st.custom = q[0]
			}
			if v, err := strconv.Atoi(f[len(f)-1]); err == nil {
				st.volume = v
			}
		default:
			rest = append(rest, line)
		}
	}
	return st, rest
}

// ruleEnd is the index after the rule starting at lines[start]: it ends at a
// blank line, a comment or the next rule.
func ruleEnd(lines []string, start int) int {
	end := start + 1
	for end < len(lines) {
		f := strings.Fields(lines[end])
		if len(f) == 0 || f[0][0] == '#' || f[0] == "Show" || f[0] == "Hide" || f[0] == "Minimal" {
			break
		}
		end++
	}
	return end
}

// RestyleBase gives the base filter's own rules the looks chosen for them.
// Without a choice the content comes back unchanged.
func RestyleBase(content string, cfg Config, ns map[string]Theme) string {
	chosen := map[string]bool{}
	for _, g := range StyleGroups {
		if g.Base && cfg.restyled(g.ID, ns) {
			chosen[g.ID] = true
		}
	}
	if len(chosen) == 0 {
		return content
	}
	eol := "\n"
	if strings.Contains(content, "\r\n") {
		eol = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); {
		group, _ := nsGroupOf(lines[i])
		if !chosen[group] {
			out = append(out, lines[i])
			i++
			continue
		}
		end := ruleEnd(lines, i)
		st, rest := readStyle(lines[i+1 : end])
		if p, themed := cfg.Palette(group, ns); themed {
			st = st.with(p)
		}
		st = st.withSound(cfg.Sound(group)).withVolume(cfg.Volume(group)).withFont(cfg.FontSize(group))
		out = append(out, lines[i])
		out = append(out, rest...)
		for _, l := range st.lines() {
			out = append(out, "\t"+l)
		}
		i = end
	}
	return strings.Join(out, eol)
}

// WithBaseLooks fills in what the base filter's own rules look and sound like,
// the default of their groups. A group with no active rule in it (hidden at
// this strictness) keeps the built-in copy of NeverSink's look.
func WithBaseLooks(groups []StyleGroup, content string) []StyleGroup {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	found := map[string]*style{}
	best := map[string]int{}
	for i, line := range lines {
		group, order := nsGroupOf(line)
		if group == "" {
			continue
		}
		if old, ok := best[group]; ok && old <= order {
			continue
		}
		st, _ := readStyle(lines[i+1 : ruleEnd(lines, i)])
		found[group], best[group] = st, order
	}
	out := append([]StyleGroup(nil), groups...)
	for i, g := range out {
		st := found[g.ID]
		if st == nil || !g.Base {
			continue
		}
		out[i].Default = st.theme()
		out[i].DefaultSound = st.sound
		if st.font > 0 {
			out[i].FontSize = st.font
		}
		out[i].HasBeam, out[i].IconShape = st.beam != "", out[i].Default.Shape
	}
	return out
}

// theme is the palette a rule's own style amounts to.
func (st *style) theme() Theme {
	t := Theme{Full: true, BgColor: st.bg, TextColor: st.text, Border: st.border, Beam: st.beam}
	if f := strings.Fields(st.icon); len(f) == 3 {
		t.Icon, t.Shape = f[1], f[2]
	}
	return t
}
