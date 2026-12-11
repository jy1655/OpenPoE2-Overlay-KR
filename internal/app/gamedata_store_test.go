package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// A pack as MrW publishes it (min_app an upstream version, craft tables newer
// than the app's) is read by the store the app makes, and the craft window
// keeps the app's Korean texts and manifest entry.
func TestTheAppsGameDataStoreReadsAPublishedPack(t *testing.T) {
	files := map[string]string{
		"craft/data/manifest.json":              `{"built_at_utc":"2026-12-11T13:42:05Z"}`,
		"craft/data/classes.json":               `{"classes":[{"itemClass":"Rings","variants":[{"page":"Rings"}]}]}`,
		"craft/data/bases.json":                 `{}`,
		"craft/data/currency-rules.source.json": `{}`,
		"craft/data/special-currencies.json":    `{"rules":{}}`,
		"craft/data/Rings.mods.json":            `{"page":"Rings","mods":[]}`,
	}
	sums := map[string]string{}
	for name, data := range files {
		sum := sha256.Sum256([]byte(data))
		sums[name] = hex.EncodeToString(sum[:])
	}
	manifest, _ := json.Marshal(map[string]any{"schema": 1, "built": "2026-12-11T13:51:23Z", "files": sums, "min_app": "2.27.0"})
	files["gamedata.json"] = string(manifest)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(data))
	}
	zw.Close()
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataDir, "gamedata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "gamedata", "gamedata.zip"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	frontend := fstest.MapFS{
		"frontend/dist/craft/data/manifest.json": {Data: []byte(`{"built_at_utc":"2026-10-08T12:00:00Z","ko":{"file":"i18n-ko.json"}}`)},
		"frontend/dist/craft/data/i18n-ko.json":  {Data: []byte(`{"lang":"ko"}`)},
	}
	s := newGameDataStore(dataDir, frontend)
	s.Open()
	t.Cleanup(func() { useGameDataTables(nil) })
	if !s.Status().Craft {
		t.Fatalf("the published pack is not read: %+v", s.Status())
	}
	builtIn := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { w.Write([]byte("app " + req.URL.Path)) })
	h := s.Middleware(builtIn)
	read := func(path string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body, _ := io.ReadAll(rec.Result().Body)
		return string(body)
	}
	if body := read("/craft/data/manifest.json"); !strings.Contains(body, `"ko":{"file":"i18n-ko.json"}`) || !strings.Contains(body, "2026-12-11T13:42:05Z") {
		t.Errorf("manifest.json: %s", body)
	}
	if body := read("/craft/data/i18n-ko.json"); body != "app /craft/data/i18n-ko.json" {
		t.Errorf("i18n-ko.json: %s", body)
	}
}
