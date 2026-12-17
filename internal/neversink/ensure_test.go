package neversink

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestEnsureAsksAgainAndTakesOnlyWhatChanged(t *testing.T) {
	body, tag, down := "NeverSink one "+strings.Repeat("x", 10000), `"v1"`, false
	asked, sent := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		sent++
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dir := t.TempDir()
	get := func(maxAge time.Duration) string {
		t.Helper()
		path, err := ensure(context.Background(), srv.URL+"/", 1, dir, maxAge, "test")
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Fields(string(data))[1]
	}
	age := func() {
		t.Helper()
		name, _ := FileName(1)
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(dir+"/"+name, old, old); err != nil {
			t.Fatal(err)
		}
	}
	step := func(what, want string, wantAsked, wantSent int) {
		t.Helper()
		if got := get(20 * time.Minute); got != want || asked != wantAsked || sent != wantSent {
			t.Errorf("%s: %q, asked %d, sent %d; want %q, %d, %d", what, got, asked, sent, want, wantAsked, wantSent)
		}
	}
	step("first", "one", 1, 1)
	step("fresh copy", "one", 1, 1)
	age()
	step("unchanged", "one", 2, 1)
	step("just compared", "one", 2, 1)
	body, tag = "NeverSink two "+strings.Repeat("x", 10000), `"v2"`
	age()
	step("changed", "two", 3, 2)
	age()
	down = true
	step("GitHub down", "two", 4, 2)
}
