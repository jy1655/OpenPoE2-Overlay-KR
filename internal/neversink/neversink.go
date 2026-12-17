// Package neversink downloads NeverSink's PoE2 filter (MIT licensed) and
// extracts the data we need from it.
package neversink

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"poe2filter/internal/prices"

	"poe2filter/internal/i18n"
)

const rawBaseURL = "https://raw.githubusercontent.com/NeverSinkDev/NeverSink-Filter-for-PoE2/main/"

// Presets are NeverSink's strictness levels, indexed by strictness.
var Presets = []string{
	"0-SOFT", "1-REGULAR", "2-SEMI-STRICT", "3-STRICT",
	"4-VERY-STRICT", "5-UBER-STRICT", "6-UBER-PLUS-STRICT",
}

// FileName returns the upstream file name of a preset.
func FileName(strictness int) (string, error) {
	if strictness < 0 || strictness >= len(Presets) {
		return "", fmt.Errorf("invalid strictness %d", strictness)
	}
	return fmt.Sprintf("NeverSink's filter 2 - %s.filter", Presets[strictness]), nil
}

// Ensure returns a local copy of the preset, asking GitHub for it when the
// cached copy is missing or was last compared longer than maxAge ago. An
// unchanged file is not sent again, so asking often costs next to nothing;
// after a game patch that renames an item, a copy made before NeverSink's
// correction is a filter the game refuses. A stale copy is used if GitHub
// fails.
func Ensure(ctx context.Context, strictness int, dir string, maxAge time.Duration, userAgent string) (string, error) {
	return ensure(ctx, rawBaseURL, strictness, dir, maxAge, userAgent)
}

func ensure(ctx context.Context, baseURL string, strictness int, dir string, maxAge time.Duration, userAgent string) (string, error) {
	name, err := FileName(strictness)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	fi, statErr := os.Stat(path)
	if statErr == nil && time.Since(fi.ModTime()) < maxAge {
		return path, nil
	}

	// With a copy at hand a slow GitHub must not hold the update up.
	timeout, etag := 60*time.Second, ""
	if statErr == nil {
		timeout = 20 * time.Second
		if b, err := os.ReadFile(etagPath(path)); err == nil {
			etag = strings.TrimSpace(string(b))
		}
	}
	dlErr := download(ctx, baseURL+url.PathEscape(name), path, etag, timeout, userAgent)
	if dlErr == nil || statErr == nil {
		return path, nil // a stale copy is still usable
	}
	return "", fmt.Errorf(i18n.T("err.neversinkDownload"), dlErr)
}

// etagPath keeps the version tag GitHub gave the copy at path.
func etagPath(path string) string { return path + ".etag" }

func download(ctx context.Context, u, dest, etag string, timeout time.Duration, userAgent string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && etag != "" {
		now := time.Now()
		return os.Chtimes(dest, now, now)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if !strings.Contains(string(data), "NeverSink") || len(data) < 10000 {
		return fmt.Errorf("unexpected content")
	}
	// The old tag goes first: a tag must never speak for another file.
	_ = os.Remove(etagPath(dest))
	if err := prices.WriteFileAtomic(dest, data); err != nil {
		return err
	}
	if tag := resp.Header.Get("ETag"); tag != "" {
		_ = prices.WriteFileAtomic(etagPath(dest), []byte(tag))
	}
	return nil
}

var quoted = regexp.MustCompile(`"([^"]+)"`)

// uncomment trims a line and drops the "#" a disabled rule carries, so the
// same parsing works for active and switched-off rules alike.
func uncomment(line string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
}

// BaseTypes returns every BaseType named in the filter (lowercase -> canonical).
// These are the names the game accepts, so generated rules stick to them.
func BaseTypes(content string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		// A strictness level switches rules off by commenting them out, but the
		// base names in them are still real game items. Reading only the active
		// rules would leave a strict filter knowing fewer bases than a soft one
		// (128 fewer at Uber Plus Strict), and every unknown base falls through
		// to the catch-all rules instead of being priced.
		line := uncomment(sc.Text())
		// Only exact lists name real items. A loose `BaseType "Catalyst"`
		// is a substring match; offered as a base and written back with
		// `==`, it matches no item and the game rejects the whole filter.
		if !strings.HasPrefix(line, "BaseType ==") {
			continue
		}
		for _, m := range quoted.FindAllStringSubmatch(line, -1) {
			out[strings.ToLower(m[1])] = m[1]
		}
	}
	return out
}

// LooseBaseTypes returns the values of the filter's loose BaseType lists
// (`BaseType "Uncut Skill Gem"`, a part of a name), lowercase. They are not
// item names, but the game accepts them, so a loose value of ours that is one
// of them (or part of one) is known.
func LooseBaseTypes(content string) []string {
	seen := map[string]bool{}
	var out []string
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := uncomment(sc.Text())
		if !strings.HasPrefix(line, "BaseType ") || strings.HasPrefix(line, "BaseType ==") {
			continue
		}
		for _, m := range quoted.FindAllStringSubmatch(line, -1) {
			if v := strings.ToLower(m[1]); !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// Classes returns the item classes the filter names (Class conditions, active
// or switched off): the classes the game knows, for checking that a rule of
// ours names no class a patch removed.
func Classes(content string) map[string]bool {
	out := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := uncomment(sc.Text())
		if !strings.HasPrefix(line, "Class ") {
			continue
		}
		for _, m := range quoted.FindAllStringSubmatch(line, -1) {
			out[strings.ToLower(m[1])] = true
		}
	}
	return out
}

// StackedBases returns the BaseTypes NeverSink ranks by stack size (rules
// with a StackSize condition: splinters, Verisium, Gold). These are the items
// that really drop in stacks; others drop one at a time.
func StackedBases(content string) map[string]bool {
	out := map[string]bool{}
	var block []string
	flush := func() {
		stacked := false
		for _, l := range block {
			if strings.HasPrefix(l, "StackSize") {
				stacked = true
			}
		}
		for _, l := range block {
			if stacked && strings.HasPrefix(l, "BaseType") {
				for _, m := range quoted.FindAllStringSubmatch(l, -1) {
					out[m[1]] = true
				}
			}
		}
		block = block[:0]
	}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := uncomment(sc.Text())
		if strings.HasPrefix(line, "Show") || strings.HasPrefix(line, "Hide") || line == "" {
			flush()
		}
		if line != "" {
			block = append(block, line)
		}
	}
	flush()
	return out
}

// ExceptionalBases returns the bases NeverSink ranks in its exceptional tiers
// (blocks tagged "$type->exotic->exceptional"). They are scanned first.
func ExceptionalBases(content string) map[string]bool {
	valuable, chance := ExceptionalBaseLists(content)
	for b := range chance {
		valuable[b] = true
	}
	return valuable
}

// ExceptionalBaseLists splits the exceptional blocks' bases in two: the ones
// worth having as exceptional items, and the ones listed for Orb of Chance
// ("$tier->chancing…"), whose value is the unique they can become.
func ExceptionalBaseLists(content string) (valuable, chance map[string]bool) {
	valuable, chance = map[string]bool{}, map[string]bool{}
	var in map[string]bool
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		// Commented-out rules count here too, for the same reason as in BaseTypes.
		line := uncomment(sc.Text())
		if strings.HasPrefix(line, "Show") || strings.HasPrefix(line, "Hide") || strings.HasPrefix(line, "Minimal") {
			switch {
			case !strings.Contains(line, "$type->exotic->exceptional"):
				in = nil
			case strings.Contains(line, "$tier->chancing"):
				in = chance
			default:
				in = valuable
			}
			continue
		}
		if in != nil && strings.HasPrefix(line, "BaseType") {
			for _, m := range quoted.FindAllStringSubmatch(line, -1) {
				in[m[1]] = true
			}
		}
	}
	return valuable, chance
}

// Style is one of NeverSink's named looks (the "!tag" on a rule), e.g.
// "apex_stier" or "currency_a". Colours are "R G B [A]" as in the filter.
type Style struct {
	Tag       string
	Category  string // part before the first "_", e.g. "currency"
	Name      string // the rest, e.g. "a"
	Count     int    // rules using the style
	Bg        string
	Text      string
	Border    string
	Effect    string // PlayEffect, e.g. "Red" or "Purple Temp"
	IconColor string
	IconShape string
}

var styleTag = regexp.MustCompile(`!([a-z0-9]+_[a-z0-9_]+)\s*$`)

// Styles returns NeverSink's named styles in file order. Only Show rules with
// a background or text colour are taken; the first rule defines a style and
// later ones only add to its count.
func Styles(content string) []Style {
	var out []Style
	index := map[string]int{}
	var cur *Style
	flush := func() {
		if cur == nil {
			return
		}
		if i, seen := index[cur.Tag]; seen {
			out[i].Count++
		} else if cur.Bg != "" || cur.Text != "" {
			cur.Count = 1
			index[cur.Tag] = len(out)
			out = append(out, *cur)
		}
		cur = nil
	}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "Show") || strings.HasPrefix(line, "Hide") || strings.HasPrefix(line, "Minimal") {
			flush()
			if m := styleTag.FindStringSubmatch(line); m != nil && strings.HasPrefix(line, "Show") {
				cat, name, _ := strings.Cut(m[1], "_")
				cur = &Style{Tag: m[1], Category: cat, Name: name}
			}
			continue
		}
		if cur == nil {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			flush()
			continue
		}
		args := strings.Join(f[1:], " ")
		switch f[0] {
		case "SetBackgroundColor":
			cur.Bg = args
		case "SetTextColor":
			cur.Text = args
		case "SetBorderColor":
			cur.Border = args
		case "PlayEffect":
			cur.Effect = args
		case "MinimapIcon":
			if len(f) == 4 {
				cur.IconColor, cur.IconShape = f[2], f[3]
			}
		}
	}
	flush()
	return out
}

// ExoticBlocks returns NeverSink's exotic gear rules verbatim: valuable bases
// ("$type->exoticbases", e.g. Absent or Lament Amulet) and identified items
// with a valuable modifier ("$type->exoticmods", HasExplicitMod). Our block
// runs first and hides leftover gear, so these must be repeated ahead of it.
// Active rules come as they are; the exotic bases are taken even when this
// strictness switches them off (they are always worth picking up), except
// the common ones (plain Breach Rings).
func ExoticBlocks(content string) []string {
	var out []string
	var cur []string
	keep := false
	flush := func() {
		if keep && len(cur) > 0 {
			out = append(out, strings.Join(cur, "\n"))
		}
		cur, keep = nil, false
	}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		raw := strings.TrimRight(sc.Text(), " \t\r")
		line := uncomment(raw)
		if strings.HasPrefix(line, "Show") || strings.HasPrefix(line, "Hide") || strings.HasPrefix(line, "Minimal") {
			flush()
			active := !strings.HasPrefix(strings.TrimSpace(raw), "#")
			bases := strings.Contains(line, "$type->exoticbases")
			mods := strings.Contains(line, "$type->exoticmods")
			switch {
			case !strings.HasPrefix(line, "Show"):
			case bases && (active || !strings.Contains(line, "$tier->commonexotic")):
				keep = true
			case mods && active:
				keep = true
			}
			if keep {
				cur = []string{line}
			}
			continue
		}
		if !keep {
			continue
		}
		if line == "" {
			flush()
			continue
		}
		cur = append(cur, "\t"+line)
	}
	flush()
	return out
}
