// Package notices reads the home panel's notices: a small JSON file kept in
// this repository (docs/notices.json), fetched at run time, cached on disk
// and shown as plain text. Nothing in a notice is ever taken as HTML: the
// body is split into paragraphs, list items and bold spans here, and the
// panel builds its own elements from them. A notice's link is kept only when
// it points at the project's GitHub repository or the Kakao Games site.
package notices

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// SourceURL is where the notices are fetched from.
const SourceURL = "https://raw.githubusercontent.com/jy1655/OpenPoE2-Overlay-KR/main/docs/notices.json"

// Limits on what a notice may hold; longer text is cut, a longer file is
// refused.
const (
	MaxFileSize  = 256 << 10
	maxNotices   = 50
	maxIDLen     = 64
	maxTitleLen  = 120
	maxBodyLen   = 4000
	maxLinkLen   = 500
	dateOnlyForm = "2006-01-02"
)

// Notice is one entry of docs/notices.json. Since and Until are dates
// (YYYY-MM-DD, both days included, local time) or RFC 3339 times; empty
// leaves that side open. MinVersion hides the notice from older apps.
type Notice struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	Pinned     bool   `json:"pinned,omitempty"`
	Since      string `json:"since,omitempty"`
	Until      string `json:"until,omitempty"`
	MinVersion string `json:"minVersion,omitempty"`
	Link       string `json:"link,omitempty"`
}

// File is the whole of docs/notices.json.
type File struct {
	Notices []Notice `json:"notices"`
}

// Span is a run of a paragraph's text, bold or not.
type Span struct {
	Text string `json:"text"`
	Bold bool   `json:"bold,omitempty"`
}

// Block is a paragraph ("p") or a list item ("li") of a notice's body.
type Block struct {
	Kind  string `json:"kind"`
	Spans []Span `json:"spans"`
}

// View is a notice as the panel shows it.
type View struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
	Pinned bool    `json:"pinned"`
	Since  string  `json:"since"`
	Link   string  `json:"link"`
	Read   bool    `json:"read"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ErrTooLarge is returned for a notices file over MaxFileSize.
var ErrTooLarge = errors.New("notices: file too large")

// Parse reads a notices file and returns the notices to show now to an app
// of version: invalid entries are dropped, text is cleaned, links outside
// the allowlist are removed. Pinned notices come first, then the newest.
func Parse(raw []byte, now time.Time, version string) ([]Notice, error) {
	if len(raw) > MaxFileSize {
		return nil, ErrTooLarge
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Notice
	for _, n := range f.Notices {
		n.ID = strings.TrimSpace(n.ID)
		if len(n.ID) > maxIDLen || !idPattern.MatchString(n.ID) || seen[n.ID] {
			continue
		}
		n.Title = cut(cleanLine(n.Title), maxTitleLen)
		n.Body = cut(cleanText(n.Body), maxBodyLen)
		if n.Title == "" {
			continue
		}
		if n.MinVersion != "" && CompareVersions(version, n.MinVersion) < 0 {
			continue
		}
		if !inWindow(n, now) {
			continue
		}
		if !AllowedLink(n.Link) {
			n.Link = ""
		}
		seen[n.ID] = true
		out = append(out, n)
		if len(out) == maxNotices {
			break
		}
	}
	slices.SortStableFunc(out, func(a, b Notice) int {
		if a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		return strings.Compare(b.Since, a.Since)
	})
	return out, nil
}

// inWindow tells whether now lies between the notice's Since and Until.
// A date that cannot be read hides the notice: a typo must not keep a
// notice up for ever.
func inWindow(n Notice, now time.Time) bool {
	if n.Since != "" {
		start, ok := parseWhen(n.Since, now.Location(), false)
		if !ok || now.Before(start) {
			return false
		}
	}
	if n.Until != "" {
		end, ok := parseWhen(n.Until, now.Location(), true)
		if !ok || !now.Before(end) {
			return false
		}
	}
	return true
}

// parseWhen reads a date or an RFC 3339 time; a date's end is the start of
// the next day.
func parseWhen(s string, loc *time.Location, end bool) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation(dateOnlyForm, s, loc); err == nil {
		if end {
			t = t.AddDate(0, 0, 1)
		}
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// AllowedLink tells whether a notice may link to u: https only, no user
// or port, and only this project's GitHub repository or the Kakao Games
// Path of Exile sites.
func AllowedLink(u string) bool {
	if u == "" || len(u) > maxLinkLen {
		return false
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || p.User != nil || p.Port() != "" || p.Opaque != "" {
		return false
	}
	switch strings.ToLower(p.Host) {
	case "poe.kakaogames.com", "poe2.kakaogames.com":
		return true
	case "github.com":
		path := strings.ToLower(p.EscapedPath())
		return path == "/jy1655/openpoe2-overlay-kr" || strings.HasPrefix(path, "/jy1655/openpoe2-overlay-kr/")
	}
	return false
}

// Blocks splits a body into paragraphs and list items. Lines starting with
// "- " or "* " are list items; blank lines end a paragraph; **text** is
// bold. Anything else, HTML included, stays literal text.
func Blocks(body string) []Block {
	var out []Block
	var para []string
	flush := func() {
		if len(para) > 0 {
			out = append(out, Block{Kind: "p", Spans: spans(strings.Join(para, " "))})
			para = nil
		}
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* "):
			flush()
			out = append(out, Block{Kind: "li", Spans: spans(strings.TrimSpace(line[2:]))})
		default:
			para = append(para, line)
		}
	}
	flush()
	return out
}

// spans splits a line at its ** marks; an unpaired mark stays as text.
func spans(line string) []Span {
	parts := strings.Split(line, "**")
	if len(parts)%2 == 0 {
		// An odd number of marks: the last one is text.
		last := len(parts) - 1
		parts[last-1] += "**" + parts[last]
		parts = parts[:last]
	}
	var out []Span
	for i, p := range parts {
		if p != "" {
			out = append(out, Span{Text: p, Bold: i%2 == 1})
		}
	}
	return out
}

// cleanText drops control characters except line breaks and normalises
// line ends.
func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r == '‮' || r == '‭' {
			return -1
		}
		return r
	}, s))
}

func cleanLine(s string) string {
	return strings.Join(strings.Fields(cleanText(s)), " ")
}

// cut shortens s to at most n runes.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n])) + "…"
}

// CompareVersions compares two versions such as "2.26.1" or "v2.27.0";
// missing parts count as 0 and anything after "-" or "+" is ignored.
func CompareVersions(a, b string) int {
	av, bv := versionParts(a), versionParts(b)
	for i := range av {
		if av[i] != bv[i] {
			if av[i] < bv[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	var out [3]int
	for i, p := range strings.SplitN(v, ".", 3) {
		n, _ := strconv.Atoi(p)
		out[i] = n
	}
	return out
}
