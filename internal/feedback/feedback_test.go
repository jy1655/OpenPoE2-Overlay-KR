package feedback

import (
	"net/url"
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	red := Redactor{Home: `C:\Users\홍길동`, Names: []string{"MyAccount#1234", "BladeQueen", "x"}, Secrets: []string{"s3cr3t-session-value"}}
	in := strings.Join([]string{
		`open C:\Users\홍길동\AppData\Roaming\OpenPoE2-Overlay-KR\config.json: denied`,
		`log c:/users/홍길동/Documents/My Games/Path of Exile 2/Client.txt`,
		`other D:\x and C:\Users\someone\Desktop\a.png`,
		`POESESSID=0123456789abcdef0123456789abcdef; path=/`,
		`"poesessid": "deadbeefdeadbeefdeadbeefdeadbeef"`,
		`bare 0123456789ABCDEF0123456789ABCDEF here`,
		`mail me at someone@example.com`,
		`trade with MyAccount#1234 as bladequeen`,
		`odd value s3cr3t-session-value seen`,
	}, "\n")
	out := red.Redact(in)
	for _, bad := range []string{"홍길동", "someone", "0123456789abcdef", "deadbeef", "0123456789ABCDEF", "example.com", "MyAccount", "bladequeen", "s3cr3t"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q left in:\n%s", bad, out)
		}
	}
	for _, want := range []string{`%USERPROFILE%\AppData\Roaming\OpenPoE2-Overlay-KR`, `%USERPROFILE%/Documents/My Games`, `D:\x`, "[이름]", "[이메일]", "POESESSID=[삭제됨]"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestLastErrors(t *testing.T) {
	log := "=== start 2026-12-09, version 2.26.0\r\nold error from yesterday\r\n" +
		"=== start 2026-12-10 10:00:00, version 2.27.0, pid 1\r\n" +
		"2026/12/10 10:00:01 fine line\r\n" +
		"2026/12/10 10:00:02 speedrun: read log: open failed\r\n" +
		"2026/12/10 10:00:03 wails error: " + strings.Repeat("x", 400) + "\r\n"
	got := LastErrors(log)
	if len(got) != 2 {
		t.Fatalf("errors = %q", got)
	}
	if !strings.Contains(got[0], "open failed") || !strings.HasSuffix(got[1], "…") {
		t.Errorf("errors = %q", got)
	}
	var many strings.Builder
	for i := 0; i < 40; i++ {
		many.WriteString("error line\n")
	}
	if n := len(LastErrors(many.String())); n != maxErrors {
		t.Errorf("kept %d lines", n)
	}
}

func TestBodyAndURL(t *testing.T) {
	red := Redactor{Home: `C:\Users\kim`, Names: []string{"Ranger"}}
	r := Report{
		Kind:        KindBug,
		Title:       "  가격  조회가   안 돼요 ",
		Description: "Ranger로 C:\\Users\\kim\\a.txt 열었더니 멈춤",
		Diag: &Diagnostics{
			AppVersion: "2.27.0", Windows: "Windows 11 24H2 (26100)", Edition: "카카오게임즈",
			UILanguage: "ko", GameLanguage: "ko", Features: []string{"overlay", "campaign_box"},
			Errors: []string{"open C:\\Users\\kim\\x: ```denied```"},
		},
	}
	title := Title(r)
	if title != "[버그] 가격 조회가 안 돼요" {
		t.Errorf("title = %q", title)
	}
	body := Body(r, red)
	for _, bad := range []string{"kim", "Ranger"} {
		if strings.Contains(body, bad) {
			t.Errorf("%q in body:\n%s", bad, body)
		}
	}
	if strings.Count(body, "```") != 2 {
		t.Errorf("fence broken:\n%s", body)
	}
	for _, want := range []string{"앱 버전: 2.27.0", "켠 기능: overlay, campaign_box", "%USERPROFILE%\\x"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q:\n%s", want, body)
		}
	}
	u, fits := IssueURL(r.Kind, title, body)
	if !fits || len(u) > MaxURLLen {
		t.Fatalf("short body does not fit: %d", len(u))
	}
	p, err := url.Parse(u)
	if err != nil || p.Host != "github.com" || p.Path != "/jy1655/OpenPoE2-Overlay-KR/issues/new" {
		t.Fatalf("url = %s", u)
	}
	if p.Query().Get("body") != body || p.Query().Get("title") != title || p.Query().Get("labels") != "bug" {
		t.Errorf("query does not round-trip")
	}

	long := Body(Report{Kind: KindFeature, Title: "x", Description: strings.Repeat("가", 5000)}, red)
	u, fits = IssueURL(KindFeature, "[제안] x", long)
	if fits || len(u) > MaxURLLen {
		t.Fatalf("long body: fits %v len %d", fits, len(u))
	}
	p, _ = url.Parse(u)
	if p.Query().Get("body") != PasteNote || p.Query().Get("labels") != "enhancement" {
		t.Errorf("long body url = %s", u)
	}
}

func TestBodyWithoutDiagnostics(t *testing.T) {
	body := Body(Report{Kind: KindFeature, Title: "t", Description: ""}, Redactor{})
	if strings.Contains(body, "진단 정보") || !strings.Contains(body, "### 제안 내용") {
		t.Errorf("body:\n%s", body)
	}
}
