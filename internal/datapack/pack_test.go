package datapack

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"poe2filter/internal/updatesign"
)

func TestLogVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "KakaoClient.txt")
	for _, tc := range []struct{ line, want string }{
		{"Driver Version: 32.0.15.9186\nLoaded version 2.12.0\nRunning Engine version 2.10.0", ""},
		{"Client version: 0.5.1\r\n2026/12/10 18:42:01 123 45 [INFO Client 42] Patch version: 0.5.10b", "0.5.10b"},
		{"Client version: 1.2.3.4", ""},
		{"2026/12/10 18:42:01 [INFO Client 1] @player: Patch 9.9.9", ""},
		{"Client version: 9.9.9\n" + strings.Repeat(" ", 3<<20) + "\nPatch: 1.0.0", "1.0.0"},
	} {
		if err := os.WriteFile(path, []byte(tc.line), 0600); err != nil {
			t.Fatal(err)
		}
		if got := LogVersion(path); got != tc.want {
			t.Fatalf("version %q, want %q", got, tc.want)
		}
	}
}

func TestFreshness(t *testing.T) {
	date := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC).UnixMilli()
	sets := []Dataset{{ID: "oldVersion", Built: "2026-12-12", Game: "0.5.9"}, {ID: "oldDate", Built: "2026-12-10", Game: "0.5.10b"}, {ID: "current", Built: "2026-12-11", Game: "0.5.10b"}}
	game := Newest("0.5.9", "0.5.10a~0.5.10b", "bad")
	if game != "0.5.10b" || strings.Join(Stale(sets, game, date), ",") != "oldVersion,oldDate" {
		t.Fatal(game, Stale(sets, game, date))
	}
}

func sampleZip(t *testing.T) []byte {
	t.Helper()
	if path := os.Getenv("OPENPOE2_TEST_PACK"); path != "" {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	add := func(name string, data []byte) {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	add("manifest.json", embedded)
	for _, s := range base.Sets {
		for _, pattern := range s.Files {
			add(strings.ReplaceAll(pattern, "*", "sample"), []byte("{}"))
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return out.Bytes()
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestDownloadAndSelectPack(t *testing.T) {
	dir := t.TempDir()
	Load(dir)
	t.Cleanup(func() { Load(dir + "-absent") })
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	before := updatesign.PublicKey
	updatesign.PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { updatesign.PublicKey = before })
	const id = "data-20261211"
	data := sampleZip(t)
	sig, err := updatesign.SignData(base64.StdEncoding.EncodeToString(priv.Seed()), id, fmt.Sprintf("%x", sha256.Sum256(data)))
	if err != nil {
		t.Fatal(err)
	}
	oldClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		var body []byte
		switch {
		case r.URL.Host == "api.github.com":
			body = []byte(`[{"tag_name":"v4.0.0"},{"tag_name":"data-20261211","prerelease":true}]`)
		case strings.HasSuffix(r.URL.Path, ".sig"):
			body = []byte(sig)
		case strings.HasSuffix(r.URL.Path, ".zip"):
			body = data
		default:
			t.Fatalf("unexpected URL %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	t.Cleanup(func() { http.DefaultClient = oldClient })
	if got, e := Check(context.Background(), dir); e != nil || got != id {
		t.Fatal(got, e)
	}
	if active.id != "" {
		t.Fatal("partially activated pack before restart")
	}
	Load(dir)
	if active.id != id {
		t.Fatal("verified pack not selected")
	}
	const asset = "frontend/dist/patch-data/modifiers.json"
	fallback := []byte("embedded")
	front := Frontend{fstest.MapFS{asset: &fstest.MapFile{Data: fallback}}}
	got, e := fs.ReadFile(front, asset)
	if e != nil || bytes.Equal(got, fallback) || !bytes.Equal(got, Bytes("frontend/src/lib/regex/modifiers.json", fallback)) {
		t.Fatal("pack was not served")
	}
	if got, e := Check(context.Background(), dir); e != nil || got != "" {
		t.Fatal("current pack downloaded again", got, e)
	}
	if err = os.WriteFile(WorkerPath(), append([]byte("unsigned\n"), data...), 0600); err != nil {
		t.Fatal(err)
	}
	Load(dir)
	if active.id != "" {
		t.Fatal("unverified pack selected")
	}
	got, e = fs.ReadFile(front, asset)
	if e != nil || !bytes.Equal(got, fallback) {
		t.Fatal("missing embedded fallback")
	}
	sig = ""
	if _, e = Check(context.Background(), dir); e == nil {
		t.Fatal("unsigned update accepted")
	}
}
