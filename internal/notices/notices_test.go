package notices

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func TestParseFiltersAndOrders(t *testing.T) {
	raw := []byte(`{"notices":[
		{"id":"old","title":"Old","body":"x","since":"2026-11-01"},
		{"id":"new","title":"New","body":"x","since":"2026-12-09"},
		{"id":"pin","title":"Pinned","body":"x","pinned":true,"since":"2026-10-01"},
		{"id":"future","title":"Later","since":"2026-12-11"},
		{"id":"expired","title":"Gone","until":"2026-12-09"},
		{"id":"today","title":"Last day","until":"2026-12-10"},
		{"id":"badDate","title":"Typo","since":"10/12/2026"},
		{"id":"needsNew","title":"Needs 2.28","minVersion":"2.28.0"},
		{"id":"","title":"no id"},
		{"id":"<script>","title":"bad id"},
		{"id":"notitle","title":"   "},
		{"id":"new","title":"duplicate"}
	]}`)
	got, err := Parse(raw, now, "2.27.0")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, n := range got {
		ids = append(ids, n.ID)
	}
	want := []string{"pin", "new", "old", "today"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
}

func TestParseMinVersion(t *testing.T) {
	raw := []byte(`{"notices":[{"id":"a","title":"A","minVersion":"2.27.0"}]}`)
	for version, n := range map[string]int{"2.26.1": 0, "2.27.0": 1, "v2.27.3": 1, "3.0.0": 1} {
		got, err := Parse(raw, now, version)
		if err != nil || len(got) != n {
			t.Errorf("version %s: %d notices (err %v), want %d", version, len(got), err, n)
		}
	}
}

func TestParseRejectsBadFiles(t *testing.T) {
	if _, err := Parse([]byte(`<html>`), now, ""); err == nil {
		t.Error("HTML parsed as notices")
	}
	big := []byte(`{"notices":[{"id":"a","title":"` + strings.Repeat("x", MaxFileSize) + `"}]}`)
	if _, err := Parse(big, now, ""); err != ErrTooLarge {
		t.Errorf("large file: err %v", err)
	}
}

func TestParseCleansText(t *testing.T) {
	raw := []byte(`{"notices":[{"id":"a","title":"  Hi\u0007 \n there ","body":"line\r\nnext‮","link":"javascript:alert(1)"}]}`)
	got, err := Parse(raw, now, "")
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if got[0].Title != "Hi there" || got[0].Body != "line\nnext" || got[0].Link != "" {
		t.Errorf("cleaned = %+v", got[0])
	}
}

func TestAllowedLink(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://github.com/jy1655/OpenPoE2-Overlay-KR":                    true,
		"https://github.com/jy1655/OpenPoE2-Overlay-KR/releases/tag/v2.27": true,
		"https://github.com/JY1655/OpenPoE2-Overlay-KR/issues":             true,
		"https://poe.kakaogames.com/forum":                                 true,
		"https://poe2.kakaogames.com/":                                     true,
		"http://github.com/jy1655/OpenPoE2-Overlay-KR":                     false,
		"https://github.com/jy1655/OpenPoE2-Overlay-KR-evil":               false,
		"https://github.com/someone/OpenPoE2-Overlay-KR":                   false,
		"https://github.com.evil.com/jy1655/OpenPoE2-Overlay-KR":           false,
		"https://evil.kakaogames.com/":                                     false,
		"https://user@github.com/jy1655/OpenPoE2-Overlay-KR":               false,
		"https://github.com:444/jy1655/OpenPoE2-Overlay-KR":                false,
		"javascript:alert(1)":                                              false,
		"":                                                                 false,
	} {
		if AllowedLink(u) != ok {
			t.Errorf("AllowedLink(%q) = %v", u, !ok)
		}
	}
}

func TestBlocks(t *testing.T) {
	got := Blocks("First **bold** line\nsame paragraph\n\n- item one\n* item **two\n<b>raw</b>")
	want := []Block{
		{Kind: "p", Spans: []Span{{Text: "First "}, {Text: "bold", Bold: true}, {Text: " line same paragraph"}}},
		{Kind: "li", Spans: []Span{{Text: "item one"}}},
		{Kind: "li", Spans: []Span{{Text: "item **two"}}},
		{Kind: "p", Spans: []Span{{Text: "<b>raw</b>"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Blocks =\n%+v\nwant\n%+v", got, want)
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"2.26.1", "2.27.0", -1}, {"v2.27.0", "2.27.0", 0}, {"2.27.0-rc1", "2.27.0", 0}, {"2.30", "2.27.9", 1}} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d", c.a, c.b, got)
		}
	}
}

func TestNewFeatures(t *testing.T) {
	saved := Features
	defer func() { Features = saved }()
	Features = []Feature{{ID: "a", Since: "2.27.0"}, {ID: "b", Since: "2.27.0"}, {ID: "c", Since: "2.24.0"}}
	if got := NewFeatures("2.26.1", nil); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("2.26.1: %v", got)
	}
	if got := NewFeatures("2.28.4", []string{"b"}); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("2.28.4 with b opened: %v", got)
	}
	if got := NewFeatures("2.29.0", nil); len(got) != 0 {
		t.Errorf("2.29.0: %v", got)
	}
}

func TestStoreRefreshCacheAndReadState(t *testing.T) {
	body := `{"notices":[{"id":"one","title":"One","body":"hello"}]}`
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	s := NewStore(dir)
	s.URL = srv.URL

	changed, err := s.Refresh(context.Background(), now, false)
	if err != nil || !changed || hits != 1 {
		t.Fatalf("first refresh: changed %v err %v hits %d", changed, err, hits)
	}
	// Not due again within RefreshEvery.
	if changed, _ := s.Refresh(context.Background(), now.Add(time.Hour), false); changed || hits != 1 {
		t.Fatalf("refresh too soon: changed %v hits %d", changed, hits)
	}
	// Due later: the server says nothing changed.
	if changed, err := s.Refresh(context.Background(), now.Add(RefreshEvery+time.Minute), false); changed || err != nil || hits != 2 {
		t.Fatalf("revalidate: changed %v err %v hits %d", changed, err, hits)
	}
	if err := s.MarkRead("one"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkOpened("settings.feedback"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkOpened("no.such"); err == nil {
		t.Error("unknown feature accepted")
	}

	// A new store reads the cache and the state from disk, offline.
	again := NewStore(dir)
	again.URL = "http://127.0.0.1:1/unreachable"
	views := again.Notices(now, "2.27.0")
	if len(views) != 1 || !views[0].Read || views[0].Blocks[0].Spans[0].Text != "hello" {
		t.Fatalf("views from disk = %+v", views)
	}
	if got := again.Opened(); !reflect.DeepEqual(got, []string{"settings.feedback"}) {
		t.Errorf("opened = %v", got)
	}
	// A failed fetch keeps the cached notices.
	if _, err := again.Refresh(context.Background(), now.Add(48*time.Hour), true); err == nil {
		t.Error("unreachable server: no error")
	}
	if len(again.Notices(now, "")) != 1 {
		t.Error("failed fetch dropped the cache")
	}
}

func TestStoreKeepsCacheOnBadFile(t *testing.T) {
	serve := `{"notices":[{"id":"one","title":"One"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(serve)) }))
	defer srv.Close()
	s := NewStore(t.TempDir())
	s.URL = srv.URL
	if _, err := s.Refresh(context.Background(), now, true); err != nil {
		t.Fatal(err)
	}
	serve = `<html>not json</html>`
	if _, err := s.Refresh(context.Background(), now, true); err == nil {
		t.Error("bad file accepted")
	}
	if len(s.Notices(now, "")) != 1 {
		t.Error("bad file replaced the cache")
	}
}

// The notices file shipped in the repository must parse and keep its link.
func TestRepositoryNoticesFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "notices.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := jsonStrict(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Notices) == 0 {
		t.Fatal("no notices")
	}
	got, err := Parse(raw, now, "2.27.0")
	if err != nil || len(got) == 0 {
		t.Fatalf("parse: %v (%d)", err, len(got))
	}
	for _, n := range f.Notices {
		if n.Link != "" && !AllowedLink(n.Link) {
			t.Errorf("notice %s: link %q not allowed", n.ID, n.Link)
		}
	}
}

func jsonStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
