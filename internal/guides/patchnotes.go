package guides

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Where the notes are published. Since 1.0.0 (2026-12-08) Grinding Gear
// Games posts Path of Exile 2 patch notes on the new community site (one
// JSON API behind pathofexile2.com and poe2.kakaogames.com); the notes of
// 0.x stay on the old forums.
const (
	CommunityEN = "https://pathofexile2.com"
	CommunityKO = "https://poe2.kakaogames.com"
	ForumEN     = "https://www.pathofexile.com"
	ForumKO     = "https://poe.kakaogames.com"

	forumListEN = "/forum/view-forum/2212"
	forumListKO = "/forum/view-forum/patch-notes2"
)

// PatchSource is one published copy of a patch note: a community post or a
// forum thread, in one language.
type PatchSource struct {
	Kind  string `json:"kind"` // "community" or "forum"
	Host  string `json:"host"`
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Date  int64  `json:"date"` // Unix ms; 0 when unknown
}

// PatchEntry is one release in the version list, with its Korean and
// English copies when both were found.
type PatchEntry struct {
	Key     string       `json:"key"`     // version and kind: "1.0.0", "0.5.5f hotfix 1"
	Version string       `json:"version"` // "1.0.0", "0.5.5b~0.5.5f"
	Kind    string       `json:"kind"`    // "patch", "hotfix", "bundle"
	Date    int64        `json:"date"`
	KO      *PatchSource `json:"ko"`
	EN      *PatchSource `json:"en"`
}

// PatchLine is a line of a patch note.
type PatchLine struct {
	Kind     string   `json:"kind"`  // "heading", "item", "text", "image"
	Level    int      `json:"level"` // heading level, or list depth (1 = top)
	Text     string   `json:"text"`
	ImageURL string   `json:"imageUrl,omitempty"`
	Section  string   `json:"section"` // the heading it is under
	Tags     []string `json:"tags"`    // "buff", "nerf", "change", "new"
	Refs     []GemRef `json:"refs"`    // gems the line names
}

// PatchDoc is a patch note in one language.
type PatchDoc struct {
	Key       string      `json:"key"`
	Lang      string      `json:"lang"` // "ko" or "en"
	Title     string      `json:"title"`
	URL       string      `json:"url"`
	FetchedAt int64       `json:"fetchedAt"`
	Lines     []PatchLine `json:"lines"`
}

// --- Titles -----------------------------------------------------------------

var (
	versionRE = regexp.MustCompile(`\d+\.\d+\.\d+[a-z]?`)
	hotfixRE  = regexp.MustCompile(`(?i)(?:hotfix|핫픽스)\s*(\d+)?`)
	skipRE    = regexp.MustCompile(`(?i)restart|maintenance|재시작|점검`)
	patchRE   = regexp.MustCompile(`(?i)patch notes?|content update|패치\s*노트|콘텐츠 업데이트`)
	bundleRE  = regexp.MustCompile(`통합|combined|compilation`)
)

// EntryKey reads the release a thread title is about. ok is false for
// threads that are not patch notes (restarts, board notices).
func EntryKey(title string) (key, version, kind string, ok bool) {
	if skipRE.MatchString(title) {
		return "", "", "", false
	}
	versions := versionRE.FindAllString(strings.ToLower(title), -1)
	if len(versions) == 0 {
		return "", "", "", false
	}
	version = versions[0]
	switch {
	case len(versions) > 1 || bundleRE.MatchString(title):
		if len(versions) > 1 {
			version = versions[0] + "~" + versions[len(versions)-1]
		}
		kind = "bundle"
		key = version + " bundle"
	case hotfixRE.MatchString(title):
		kind = "hotfix"
		key = version + " hotfix"
		if n := hotfixRE.FindStringSubmatch(title)[1]; n != "" {
			key += " " + n
		}
	case patchRE.MatchString(title):
		kind, key = "patch", version
	default:
		return "", "", "", false
	}
	return key, version, kind, true
}

// MergeEntries pairs the Korean and English copies by release, newest
// first. A community post wins over a forum thread of the same release
// (the 1.0.0 forum thread only links to the post).
func MergeEntries(sources map[string][]PatchSource) []PatchEntry {
	byKey := map[string]*PatchEntry{}
	var keys []string
	for lang, list := range sources {
		for i := range list {
			src := list[i]
			key, version, kind, ok := EntryKey(src.Title)
			if !ok {
				continue
			}
			e := byKey[key]
			if e == nil {
				e = &PatchEntry{Key: key, Version: version, Kind: kind}
				byKey[key] = e
				keys = append(keys, key)
			}
			slot := &e.KO
			if lang == "en" {
				slot = &e.EN
			}
			if *slot == nil || ((*slot).Kind == "forum" && src.Kind == "community") {
				*slot = &src
			}
		}
	}
	out := make([]PatchEntry, 0, len(keys))
	for _, k := range keys {
		e := byKey[k]
		for _, s := range []*PatchSource{e.KO, e.EN} {
			if s != nil && s.Date > e.Date {
				e.Date = s.Date
			}
		}
		out = append(out, *e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return out[i].Key > out[j].Key
	})
	return out
}

// --- Community posts (JSON) -------------------------------------------------

type communityNode struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Attrs   json.RawMessage `json:"attrs"`
	Content []communityNode `json:"content"`
}

type communityPost struct {
	ID         json.Number   `json:"id"`
	Title      string        `json:"title"`
	Type       string        `json:"type"`
	CreateTime string        `json:"createTime"`
	Content    communityNode `json:"content"`
}

// ParseCommunityList reads the community API's post list: each post's
// source and, since the list carries the full text, its lines.
func ParseCommunityList(data []byte, host string) ([]PatchSource, map[string][]PatchLine, error) {
	var list struct {
		Data []communityPost `json:"data"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, nil, fmt.Errorf("community list: %w", err)
	}
	var out []PatchSource
	docs := map[string][]PatchLine{}
	for _, p := range list.Data {
		src := communitySource(p, host)
		out = append(out, src)
		docs[src.ID] = CommunityLines(p.Content)
	}
	return out, docs, nil
}

// ParseCommunityPost reads one post of the community API.
func ParseCommunityPost(data []byte, host string) (PatchSource, []PatchLine, error) {
	var one struct {
		Data communityPost `json:"data"`
	}
	if err := json.Unmarshal(data, &one); err != nil {
		return PatchSource{}, nil, fmt.Errorf("community post: %w", err)
	}
	return communitySource(one.Data, host), CommunityLines(one.Data.Content), nil
}

func communitySource(p communityPost, host string) PatchSource {
	src := PatchSource{Kind: "community", Host: host, ID: p.ID.String(), Title: strings.TrimSpace(p.Title)}
	src.URL = host + "/community/post/" + src.ID
	if t, err := time.Parse(time.RFC3339, p.CreateTime); err == nil {
		src.Date = t.UnixMilli()
	}
	return src
}

// CommunityLines flattens a post's document (headings, lists, paragraphs)
// into lines.
func CommunityLines(doc communityNode) []PatchLine {
	var lines []PatchLine
	section := ""
	var walk func(n communityNode, depth int)
	walk = func(n communityNode, depth int) {
		switch n.Type {
		case "heading":
			text := nodeText(n)
			if text == "" {
				return
			}
			var a struct {
				Level int `json:"level"`
			}
			_ = json.Unmarshal(n.Attrs, &a)
			section = text
			lines = append(lines, PatchLine{Kind: "heading", Level: max(a.Level, 1), Text: text, Section: section})
		case "bulletList", "orderedList":
			for _, c := range n.Content {
				walk(c, depth+1)
			}
		case "listItem", "paragraph", "blockquote":
			kind, level := "text", 0
			if n.Type == "listItem" {
				kind, level = "item", max(depth, 1)
			}
			// Images may be inline in paragraphs and nested inside list items.
			var buf strings.Builder
			flush := func() {
				if t := cleanText(buf.String()); t != "" {
					lines = append(lines, PatchLine{Kind: kind, Level: level, Text: t, Section: section})
				}
				buf.Reset()
			}
			var inline func(communityNode)
			inline = func(c communityNode) {
				switch c.Type {
				case "image", "bulletList", "orderedList":
					flush()
					walk(c, depth)
				case "text":
					buf.WriteString(c.Text)
				case "hardBreak":
					buf.WriteByte(' ')
				default:
					if c.Type == "paragraph" {
						buf.WriteByte(' ')
					}
					for _, child := range c.Content {
						inline(child)
					}
				}
			}
			for _, c := range n.Content {
				inline(c)
			}
			flush()
		case "image":
			var attrs struct{ Src, Alt, Title string }
			if json.Unmarshal(n.Attrs, &attrs) == nil {
				lines = appendImage(lines, attrs.Src, cmp.Or(attrs.Alt, attrs.Title), section)
			}
		case "horizontalRule", "hardBreak":
		default:
			for _, c := range n.Content {
				walk(c, depth)
			}
		}
	}
	walk(doc, 0)
	return lines
}

func nodeText(n communityNode) string {
	var b strings.Builder
	var walk func(n communityNode)
	walk = func(n communityNode) {
		switch n.Type {
		case "text":
			b.WriteString(n.Text)
		case "hardBreak":
			b.WriteByte(' ')
		}
		for _, c := range n.Content {
			if c.Type == "bulletList" || c.Type == "orderedList" {
				continue
			}
			walk(c)
		}
	}
	walk(n)
	return cleanText(b.String())
}

func cleanText(s string) string { return strings.Join(strings.Fields(s), " ") }

// --- Forum (HTML) -----------------------------------------------------------

var (
	forumRowRE  = regexp.MustCompile(`(?s)<div class="title">\s*<a href="/forum/view-thread/(\d+)">\s*(.*?)\s*</a>.*?class="post_date">,?\s*([^<]*)<`)
	tagRE       = regexp.MustCompile(`(?s)<(/?)([a-zA-Z][a-zA-Z0-9]*)([^>]*)>|<!--.*?-->`)
	hrefRE      = regexp.MustCompile(`href\s*=\s*"([^"]*)"`)
	classAttrRE = regexp.MustCompile(`class\s*=\s*"([^"]*)"`)
	koDateRE    = regexp.MustCompile(`(\d{4})\. (\d{1,2})\. (\d{1,2})\. (오전|오후) (\d{1,2}):(\d{2}):(\d{2})`)
)

// ParseForumList reads a forum board page's thread list.
func ParseForumList(page []byte, host string) []PatchSource {
	var out []PatchSource
	for _, m := range forumRowRE.FindAllSubmatch(page, -1) {
		title := cleanText(html.UnescapeString(string(m[2])))
		out = append(out, PatchSource{
			Kind: "forum", Host: host, ID: string(m[1]), Title: title,
			URL:  host + "/forum/view-thread/" + string(m[1]),
			Date: forumDate(strings.TrimSpace(html.UnescapeString(string(m[3])))),
		})
	}
	return out
}

// forumDate reads "Dec 8, 2026, 10:49:05 AM" and "2026. 11. 17. 오전
// 8:15:56" (local time of the site; read as UTC, close enough to order).
func forumDate(s string) int64 {
	if t, err := time.Parse("Jan 2, 2006, 3:04:05 PM", s); err == nil {
		return t.UnixMilli()
	}
	if m := koDateRE.FindStringSubmatch(s); m != nil {
		n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
		h := n(5) % 12
		if m[4] == "오후" {
			h += 12
		}
		return time.Date(n(1), time.Month(n(2)), n(3), h, n(6), n(7), 0, time.UTC).UnixMilli()
	}
	return 0
}

// ForumThreadLines reads the first post of a forum thread page: headings
// (h1–h4 and lines in bold alone), list items with their depth, and text.
func ForumThreadLines(page []byte) []PatchLine {
	s := string(page)
	start := strings.Index(s, "forumPostListTable")
	if start < 0 {
		return nil
	}
	i := strings.Index(s[start:], `<div class="content">`)
	if i < 0 {
		return nil
	}
	s = s[start+i+len(`<div class="content">`):]
	// The post ends where its content <div> closes; news posts have no
	// signature after it.
	depth := 1
	for _, m := range tagRE.FindAllStringSubmatchIndex(s, -1) {
		if m[4] < 0 || !strings.EqualFold(s[m[4]:m[5]], "div") || strings.HasSuffix(s[m[6]:m[7]], "/") {
			continue
		}
		if s[m[2]:m[3]] == "/" {
			depth--
		} else {
			depth++
		}
		if depth == 0 {
			s = s[:m[0]]
			break
		}
	}
	return htmlLines(s)
}

func htmlLines(s string) []PatchLine {
	var lines []PatchLine
	var cur strings.Builder
	section := ""
	listDepth := 0
	inItem := false
	heading := 0
	boldOnly := true // the line so far is inside <strong> or <b>
	bold := 0
	skip := 0 // inside <style>, <script>, struck-out text, a spoiler title or an in-page link
	var skipStack []string

	flush := func() {
		text := cleanText(cur.String())
		cur.Reset()
		lineBold := boldOnly
		boldOnly = true
		if text == "" {
			return
		}
		switch {
		case heading > 0:
			section = text
			lines = append(lines, PatchLine{Kind: "heading", Level: heading, Text: text, Section: section})
		case inItem:
			lines = append(lines, PatchLine{Kind: "item", Level: max(listDepth, 1), Text: text, Section: section})
		case lineBold:
			section = text
			lines = append(lines, PatchLine{Kind: "heading", Level: 4, Text: text, Section: section})
		default:
			lines = append(lines, PatchLine{Kind: "text", Text: text, Section: section})
		}
	}

	pos := 0
	for _, m := range tagRE.FindAllStringSubmatchIndex(s, -1) {
		if skip == 0 {
			text := html.UnescapeString(s[pos:m[0]])
			if strings.TrimSpace(text) != "" {
				if bold == 0 {
					boldOnly = false
				}
				cur.WriteString(text)
			}
		}
		pos = m[1]
		if m[4] < 0 { // a comment
			continue
		}
		closing := s[m[2]:m[3]] == "/"
		name := strings.ToLower(s[m[4]:m[5]])
		attrs := s[m[6]:m[7]]
		if skip > 0 {
			if closing && len(skipStack) > 0 && skipStack[len(skipStack)-1] == name {
				skipStack = skipStack[:len(skipStack)-1]
				skip--
			} else if !closing && name == skipStack[len(skipStack)-1] && !strings.HasSuffix(attrs, "/") {
				skipStack = append(skipStack, name)
				skip++
			}
			continue
		}
		if !closing {
			switch name {
			case "style", "script", "del", "s", "strike":
				skip, skipStack = 1, []string{name}
				continue
			case "div":
				if c := classAttrRE.FindStringSubmatch(attrs); c != nil && strings.Contains(c[1], "spoilerTitle") {
					skip, skipStack = 1, []string{name}
					continue
				}
			case "a":
				// Table-of-contents links and "back to top" point inside the page.
				if h := hrefRE.FindStringSubmatch(attrs); h != nil && strings.HasPrefix(h[1], "#") {
					skip, skipStack = 1, []string{name}
					continue
				}
			}
		}
		switch name {
		case "img":
			if !closing {
				flush()
				lines = appendImage(lines, imageAttr(attrs, "src"), imageAttr(attrs, "alt"), section)
			}
		case "strong", "b":
			if closing {
				bold = max(bold-1, 0)
			} else {
				bold++
			}
		case "h1", "h2", "h3", "h4", "h5", "h6":
			flush()
			if closing {
				heading = 0
			} else {
				heading = int(name[1] - '0')
			}
		case "ul", "ol":
			flush()
			if closing {
				listDepth = max(listDepth-1, 0)
			} else {
				listDepth++
			}
			inItem = false
		case "li":
			flush()
			inItem = !closing
		case "br", "p", "div", "tr", "table", "hr", "td":
			flush()
		}
	}
	if skip == 0 && pos < len(s) {
		if text := html.UnescapeString(s[pos:]); strings.TrimSpace(text) != "" {
			if bold == 0 {
				boldOnly = false
			}
			cur.WriteString(text)
		}
	}
	flush()
	return lines
}
