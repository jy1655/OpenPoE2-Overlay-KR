package guides

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"poe2filter/internal/overlay"
)

func TestCommunityPatchImages(t *testing.T) {
	// These are the four sets of assets from the Korean 1.0.0 post 1278.
	for _, tc := range []struct{ path, caption string }{
		{"2026-12-08/Knight2.png ", "듀얼리스트 · 나이트"},
		{"2026-12-10/Master5.png", "듀얼리스트 · 마스터 앳 암즈"},
		{"2026-12-08/Assassin_Tree_Part1.png", "쉐도우 · 어쌔신"},
		{"2026-12-08/Infiltrator_Part2.png", "쉐도우 · 인필트레이터"},
		{"another-release/Knight2.png", "Original caption"},
	} {
		raw := "https://web.poecdn.com/public/news/" + tc.path
		post := `{"data":{"content":{"type":"doc","content":[{"type":"heading","content":[{"type":"text","text":"Class"}]},{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Before"},{"type":"image","attrs":{"src":"` + raw + `","alt":"Original caption"}},{"type":"text","text":"After"}]}]}]}]}}}`
		_, lines, err := ParseCommunityPost([]byte(post), CommunityKO)
		if err != nil || len(lines) != 4 {
			t.Fatalf("%s: lines=%v err=%v", tc.path, lines, err)
		}
		img := lines[2]
		if img.Kind != "image" || img.Text != tc.caption || img.ImageURL != strings.TrimSpace(raw) || img.Section != "Class" || lines[1].Text != "Before" || lines[3].Text != "After" {
			t.Errorf("%s: %+v", tc.path, lines)
		}
	}
}

func TestForumPatchImages(t *testing.T) {
	lines := ForumThreadLines(readFixture(t, "forum_thread_ko.html"))
	for _, line := range lines {
		if line.Kind == "image" && line.ImageURL == "https://web.poecdn.com/public/news/2026-08-27/055Infographic.png" {
			return
		}
	}
	t.Fatal("missing patch infographic")
}

func TestPatchImageSource(t *testing.T) {
	lines := htmlLines(`<p><img data-src="https://unrelated.invalid/example" ALT='Patch &amp; notes' SRC='https://web.poecdn.com/a.png'></p>`)
	if len(lines) != 1 || lines[0].Text != "Patch & notes" {
		t.Fatal(lines)
	}
	s := &Service{}
	for _, raw := range []string{"file:///C:/a.png", "http://web.poecdn.com/a", "https://web.poecdn.com.invalid/a", "https://user@web.poecdn.com/a"} {
		if _, err := s.ReadPatchImage(context.Background(), raw); err == nil || err.Error() != "invalid patch image" {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

func TestPatchImageGlossary(t *testing.T) {
	for input, want := range map[string]string{
		"Puzzle: DIVINE ORB, Area Level":  "Puzzle: 신성한 오브, 지역 레벨",
		"Before Abiding Hex!":             "Before 변치 않는 사술!",
		"17.5% increased Physical Damage": "물리 피해 17.5% 증가",
		"Gain 28 to maximum Life":         "Gain 생명력 최대치 28",
		"SuperDivine Orbital":             "SuperDivine Orbital",
	} {
		if got := patchTerms().translate(input); got != want {
			t.Errorf("%q: %q, want %q", input, got, want)
		}
	}
}

func TestReadPatchImageWindowsOCR(t *testing.T) {
	s := NewService(t.TempDir())
	const raw = "https://web.poecdn.com/public/news/example.png"
	if !overlay.OCRLanguageInstalled("en-US") {
		if _, err := s.ReadPatchImage(context.Background(), raw); err == nil || err.Error() != "english-ocr-unavailable" {
			t.Fatalf("missing pack: %v", err)
		}
		t.Skip("no Windows English OCR pack")
	}
	src := readFixture(t, "ocr_terms.png")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "https://unrelated.invalid/asset", http.StatusFound)
			return
		}
		if r.Header.Get("X-Original-Host") != "web.poecdn.com" {
			t.Error("followed external redirect")
		}
		w.Write(src)
	}))
	defer server.Close()
	s.fetch.Gap = 0
	s.fetch.Client = &http.Client{Transport: hostRewrite{server.URL}}
	if _, err := s.ReadPatchImage(context.Background(), "https://web.poecdn.com/redirect"); err == nil {
		t.Error("external redirect accepted")
	}
	got, err := s.ReadPatchImage(context.Background(), raw)
	if err != nil || strings.TrimSpace(got) != "신성한 오브 Puzzle" {
		t.Fatalf("OCR: %q, %v", got, err)
	}
	t.Logf("Windows English OCR with glossary: %q", got)
}
