// Package feedback builds a GitHub issue for a bug report or a feature
// request from inside the app. There is no server: the app opens the
// repository's "new issue" page with the title and body filled in, and the
// player sends it from GitHub, after seeing exactly what it holds. The
// diagnostic part is redacted before it is shown: no session ids, no
// account or character names, no paths that name the Windows user.
package feedback

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// NewIssueURL is the repository's "new issue" page.
const NewIssueURL = "https://github.com/jy1655/OpenPoE2-Overlay-KR/issues/new"

// MaxURLLen is the longest prefilled address the app opens; GitHub and
// browsers refuse or cut much longer ones (GitHub answers 414 past ~8 KB).
const MaxURLLen = 7000

// Limits on the form's fields.
const (
	MaxTitleLen = 200
	MaxDescLen  = 20000
	maxErrors   = 15
	maxErrorLen = 300
)

// Kinds of report.
const (
	KindBug     = "bug"
	KindFeature = "feature"
)

// Diagnostics is what "진단 정보 포함" adds to a report.
type Diagnostics struct {
	AppVersion   string   `json:"appVersion"`
	Windows      string   `json:"windows"`
	Edition      string   `json:"edition"`
	UILanguage   string   `json:"uiLanguage"`
	GameLanguage string   `json:"gameLanguage"`
	Features     []string `json:"features"`
	Errors       []string `json:"errors"`
}

// Report is the form's content.
type Report struct {
	Kind        string       `json:"kind"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Diag        *Diagnostics `json:"diag"`
}

// Redactor takes out of a text what must not leave the PC: the user's
// profile folder (as %USERPROFILE%), other users' folders, session ids and
// cookies, e-mail addresses and the names it was given (account and
// character names).
type Redactor struct {
	Home    string
	Names   []string
	Secrets []string
}

var (
	// POESESSID=…, "POESESSID": "…", poesessid: … and similar.
	sessionPattern = regexp.MustCompile(`(?i)(poesessid|sessid|session|cookie|token|authorization)(["']?\s*[:=]\s*["']?)([^\s"';,&]+)`)
	// A long hex or base64-ish token on its own (a session id is 32 hex).
	tokenPattern = regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	// C:\Users\<name>\ or C:/Users/<name>/ of any user.
	usersPattern = regexp.MustCompile(`(?i)\b[a-z]:[\\/]+users[\\/]+[^\\/\s"'<>|:*?]+`)
)

// Redact returns s with the private parts replaced.
func (r Redactor) Redact(s string) string {
	if r.Home != "" {
		for _, home := range []string{r.Home, strings.ReplaceAll(r.Home, `\`, `/`), strings.ReplaceAll(r.Home, `/`, `\`)} {
			s = replaceFold(s, home, "%USERPROFILE%")
		}
	}
	for _, secret := range r.Secrets {
		if len(secret) >= 8 {
			s = strings.ReplaceAll(s, secret, "[삭제됨]")
		}
	}
	s = usersPattern.ReplaceAllString(s, "%USERPROFILE%")
	s = sessionPattern.ReplaceAllString(s, "${1}${2}[삭제됨]")
	s = tokenPattern.ReplaceAllString(s, "[삭제됨]")
	s = emailPattern.ReplaceAllString(s, "[이메일]")
	for _, name := range r.Names {
		if name = strings.TrimSpace(name); utf8.RuneCountInString(name) >= 2 {
			s = replaceFold(s, name, "[이름]")
		}
	}
	return s
}

// replaceFold replaces every occurrence of old in s, ignoring case.
func replaceFold(s, old, repl string) string {
	if old == "" {
		return s
	}
	re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(old))
	return re.ReplaceAllLiteralString(s, repl)
}

// LastErrors picks the error lines of the app's log (crash.log) from its
// latest start: the last ones first cut to maxErrors lines.
func LastErrors(logText string) []string {
	if i := strings.LastIndex(logText, "=== start "); i >= 0 {
		logText = logText[i:]
	}
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(logText, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		low := strings.ToLower(line)
		if line == "" || !(strings.Contains(low, "error") || strings.Contains(low, "fail") ||
			strings.Contains(low, "panic") || strings.Contains(low, "fatal") || strings.HasPrefix(low, "goroutine ")) {
			continue
		}
		if utf8.RuneCountInString(line) > maxErrorLen {
			line = string([]rune(line)[:maxErrorLen]) + "…"
		}
		out = append(out, line)
	}
	if len(out) > maxErrors {
		out = out[len(out)-maxErrors:]
	}
	return out
}

// Title returns the issue's title: the form's, with the kind in front.
func Title(r Report) string {
	title := strings.Join(strings.Fields(r.Title), " ")
	if utf8.RuneCountInString(title) > MaxTitleLen {
		title = string([]rune(title)[:MaxTitleLen])
	}
	prefix := "[버그] "
	if r.Kind == KindFeature {
		prefix = "[제안] "
	}
	return prefix + title
}

// Body returns the issue's body in Markdown. The diagnostic part goes in a
// fenced block so nothing in it renders as Markdown.
func Body(r Report, red Redactor) string {
	var b strings.Builder
	desc := strings.TrimSpace(strings.ReplaceAll(r.Description, "\r\n", "\n"))
	if utf8.RuneCountInString(desc) > MaxDescLen {
		desc = string([]rune(desc)[:MaxDescLen])
	}
	if r.Kind == KindFeature {
		b.WriteString("### 제안 내용\n\n")
	} else {
		b.WriteString("### 무슨 일이 있었나요\n\n")
	}
	if desc == "" {
		desc = "(내용 없음)"
	}
	b.WriteString(red.Redact(desc))
	b.WriteString("\n")
	if r.Diag != nil {
		d := r.Diag
		b.WriteString("\n### 진단 정보\n\n```text\n")
		line := func(k, v string) {
			if v == "" {
				v = "-"
			}
			b.WriteString(k + ": " + red.Redact(v) + "\n")
		}
		line("앱 버전", d.AppVersion)
		line("Windows", d.Windows)
		line("게임 버전", d.Edition)
		line("앱 언어", d.UILanguage)
		line("게임 언어", d.GameLanguage)
		line("켠 기능", strings.Join(d.Features, ", "))
		if len(d.Errors) > 0 {
			b.WriteString("최근 오류:\n")
			for _, e := range d.Errors {
				b.WriteString("  " + strings.ReplaceAll(red.Redact(e), "```", "'''") + "\n")
			}
		} else {
			b.WriteString("최근 오류: 없음\n")
		}
		b.WriteString("```\n")
	}
	b.WriteString("\n_OpenPoE2 Overlay KR 앱의 버그·제안 양식으로 작성했습니다. 스크린샷은 직접 첨부해 주세요._\n")
	return b.String()
}

// IssueURL returns the "new issue" address with the title and body filled
// in, and whether the body fits in it. When it does not, the address holds
// the title and a note asking to paste the body, which the caller puts on
// the clipboard.
func IssueURL(kind, title, body string) (string, bool) {
	label := "bug"
	if kind == KindFeature {
		label = "enhancement"
	}
	build := func(body string) string {
		q := url.Values{}
		q.Set("title", title)
		q.Set("body", body)
		q.Set("labels", label)
		return NewIssueURL + "?" + q.Encode()
	}
	if u := build(body); len(u) <= MaxURLLen {
		return u, true
	}
	return build(PasteNote), false
}

// PasteNote stands in for a body too long for the address.
const PasteNote = "본문이 길어 주소에 담지 못했습니다. OpenPoE2 Overlay KR이 본문을 클립보드에 복사했으니 여기에 붙여넣어 주세요(Ctrl+V)."
