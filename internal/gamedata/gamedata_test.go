package gamedata

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"poe2filter/internal/campaign"
)

var (
	oldCraft = time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)
	newCraft = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
)

// sampleFiles is a small but whole pack: craft tables with one page and a
// campaign guide newer than the built-in one.
func sampleFiles(craftBuilt time.Time) map[string][]byte {
	guide := fmt.Sprintf(`{"built":%q,"acts":[{"id":"act9","en":"Act 9","tr":"Act 9","areas":[{"id":"G9_1","name":"New Area","notes":[]}]}]}`,
		time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
	return map[string][]byte{
		"craft/data/manifest.json":              []byte(fmt.Sprintf(`{"built_at_utc":%q}`, craftBuilt.Format(time.RFC3339Nano))),
		"craft/data/classes.json":               []byte(`{"classes":[{"itemClass":"Rings","variants":[{"page":"Rings"}]}]}`),
		"craft/data/bases.json":                 []byte(`{}`),
		"craft/data/currency-rules.source.json": []byte(`{}`),
		"craft/data/special-currencies.json":    []byte(`{"rules":{}}`),
		"craft/data/Rings.mods.json":            []byte(`{"page":"Rings","mods":[]}`),
		"campaign/guide.json":                   []byte(guide),
	}
}

func manifestFor(files map[string][]byte, edit func(*Manifest)) []byte {
	m := Manifest{Schema: Schema, Built: newCraft, Files: map[string]string{}}
	for name, data := range files {
		sum := sha256.Sum256(data)
		m.Files[name] = hex.EncodeToString(sum[:])
	}
	if edit != nil {
		edit(&m)
	}
	raw, _ := json.Marshal(m)
	return raw
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func packOf(t *testing.T, files map[string][]byte, edit func(*Manifest)) []byte {
	all := map[string][]byte{manifestName: manifestFor(files, edit)}
	for k, v := range files {
		all[k] = v
	}
	return zipOf(t, all)
}

func TestParseAcceptsAWholePack(t *testing.T) {
	p, err := Parse(packOf(t, sampleFiles(newCraft), nil), "2.27.0")
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasCraft() || !p.CraftBuilt().Equal(newCraft) || p.Guide() == nil {
		t.Fatalf("craft %v %v, guide %v", p.HasCraft(), p.CraftBuilt(), p.Guide())
	}
	if p.Guide().Credit == "" {
		t.Error("a downloaded guide lost the notes' credit")
	}
	if data, ok := p.CraftFile("Rings.mods.json"); !ok || !bytes.Contains(data, []byte("Rings")) {
		t.Error("craft page not readable")
	}
}

func TestParseRefusesBrokenPacks(t *testing.T) {
	cases := map[string]func() []byte{
		"hash": func() []byte {
			files := sampleFiles(newCraft)
			raw := manifestFor(files, nil)
			files["craft/data/bases.json"] = []byte(`{"changed":1}`)
			files[manifestName] = raw
			return zipOf(t, files)
		},
		"unlisted file": func() []byte {
			files := sampleFiles(newCraft)
			raw := manifestFor(files, nil)
			files["craft/data/extra.json"] = []byte(`{}`)
			files[manifestName] = raw
			return zipOf(t, files)
		},
		"missing page": func() []byte {
			files := sampleFiles(newCraft)
			delete(files, "craft/data/Rings.mods.json")
			return packOf(t, files, nil)
		},
		"missing core file": func() []byte {
			files := sampleFiles(newCraft)
			delete(files, "craft/data/classes.json")
			return packOf(t, files, nil)
		},
		"schema": func() []byte {
			return packOf(t, sampleFiles(newCraft), func(m *Manifest) { m.Schema = Schema + 1 })
		},
		"newer app needed": func() []byte {
			return packOf(t, sampleFiles(newCraft), func(m *Manifest) { m.MinApp = "9.0.0" })
		},
		"path outside": func() []byte {
			files := sampleFiles(newCraft)
			files["../evil.json"] = []byte(`{}`)
			return packOf(t, files, nil)
		},
		"code file": func() []byte {
			files := sampleFiles(newCraft)
			files["craft/data/engine.mjs"] = []byte(`alert(1)`)
			return packOf(t, files, nil)
		},
		"bad json": func() []byte {
			files := sampleFiles(newCraft)
			files["craft/data/bases.json"] = []byte(`{`)
			return packOf(t, files, nil)
		},
		"guide without acts": func() []byte {
			files := sampleFiles(newCraft)
			files["campaign/guide.json"] = []byte(`{"built":"2030-01-01T00:00:00Z","acts":[]}`)
			return packOf(t, files, nil)
		},
	}
	for name, build := range cases {
		if _, err := Parse(build(), "2.27.0"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseTakesAPackWithOnlyTheGuide(t *testing.T) {
	files := map[string][]byte{"campaign/guide.json": sampleFiles(newCraft)["campaign/guide.json"]}
	p, err := Parse(packOf(t, files, nil), "dev")
	if err != nil {
		t.Fatal(err)
	}
	if p.HasCraft() || p.Guide() == nil {
		t.Fatal("guide-only pack read wrong")
	}
}

func TestOlderVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"2.26.2", "2.27.0", true}, {"2.27.0", "2.27.0", false}, {"2.28.0", "2.27.5", false}, {"dev", "9.0.0", false}} {
		if got := olderVersion(c.a, c.b); got != c.want {
			t.Errorf("olderVersion(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

// release serves a release listing and its pack the way GitHub does.
type release struct {
	pack    []byte
	stamp   time.Time
	digest  string
	noAsset bool
	gets    int
}

func (r *release) server(t *testing.T) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/releases/tags/"+DefaultTag):
			assets := []releaseAsset{}
			if !r.noAsset {
				assets = append(assets, releaseAsset{Name: AssetName, Size: int64(len(r.pack)), UpdatedAt: r.stamp,
					URL: srv.URL + "/download/" + AssetName, Digest: r.digest})
			}
			json.NewEncoder(w).Encode(map[string]any{"assets": assets})
		case req.URL.Path == "/download/"+AssetName:
			r.gets++
			w.Write(r.pack)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newStore(t *testing.T, srv *httptest.Server, dir string) *Store {
	s := New(dir, "2.27.0", oldCraft)
	s.API = srv.URL
	s.HTTP = srv.Client()
	return s
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func TestStoreDownloadsUsesAndServesThePack(t *testing.T) {
	pack := packOf(t, sampleFiles(newCraft), nil)
	sum := sha256.Sum256(pack)
	rel := &release{pack: pack, stamp: time.Now(), digest: "sha256:" + hex.EncodeToString(sum[:])}
	srv := rel.server(t)
	dir := t.TempDir()
	s := newStore(t, srv, dir)
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if !st.Craft {
		t.Fatalf("status %+v", st)
	}
	builtIn := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("built-in")) })
	h := s.Middleware(builtIn)
	if code, body := get(t, h, "/craft/data/Rings.mods.json"); code != 200 || !strings.Contains(body, `"Rings"`) {
		t.Errorf("pack page: %d %s", code, body)
	}
	if code, _ := get(t, h, "/craft/data/Amulets.mods.json"); code != 404 {
		t.Errorf("a page the pack lacks must not come from the app's own tables: %d", code)
	}
	if _, body := get(t, h, "/craft/app.mjs"); body != "built-in" {
		t.Error("code files must come from the app")
	}
	fsys := s.CraftFS(nil, "frontend/dist/craft/data")
	if names, _ := fs.Glob(fsys, "frontend/dist/craft/data/*.mods.json"); len(names) != 1 {
		t.Errorf("craft FS pages %v", names)
	}

	// The same release is not downloaded again.
	if err := s.Refresh(context.Background()); err != nil || rel.gets != 1 {
		t.Fatalf("second refresh: %v, downloads %d", err, rel.gets)
	}
	// A restart reads the stored pack.
	again := newStore(t, srv, dir)
	again.Open()
	if !again.Status().Craft {
		t.Error("stored pack not used after a restart")
	}
	// A release without the pack goes back to the built-in data.
	rel.noAsset = true
	if err := again.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := again.Status(); st.Craft {
		t.Errorf("after the pack was taken away: %+v", st)
	}
	if code, body := get(t, again.Middleware(builtIn), "/craft/data/Rings.mods.json"); code != 200 || body != "built-in" {
		t.Errorf("built-in tables not served: %d %s", code, body)
	}
}

func TestStoreKeepsTheAppsNewerTables(t *testing.T) {
	rel := &release{pack: packOf(t, sampleFiles(oldCraft.Add(-time.Hour)), nil), stamp: time.Now()}
	s := newStore(t, rel.server(t), t.TempDir())
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Craft {
		t.Errorf("older craft tables must not replace the app's: %+v", st)
	}
}

func TestStoreRefusesADigestMismatch(t *testing.T) {
	rel := &release{pack: packOf(t, sampleFiles(newCraft), nil), stamp: time.Now(), digest: "sha256:" + strings.Repeat("0", 64)}
	s := newStore(t, rel.server(t), t.TempDir())
	if err := s.Refresh(context.Background()); err == nil || s.Status().Craft {
		t.Fatalf("mismatched pack accepted: %v", err)
	}
}

func TestCraftRulesNewerThanTheTablesMakeThePackNewer(t *testing.T) {
	files := sampleFiles(oldCraft.Add(-time.Hour))
	files["craft/data/craft-rules.json"] = []byte(`{"built":"2026-12-11T00:00:00Z","fracture":{"minFracturable":4}}`)
	p, err := Parse(packOf(t, files, nil), "2.27.0")
	if err != nil {
		t.Fatal(err)
	}
	if !p.CraftBuilt().After(oldCraft) {
		t.Fatalf("craft time %v: a rules change must count as newer", p.CraftBuilt())
	}
}

func TestUseDirReadsAFolderWhateverItsTimes(t *testing.T) {
	dir := t.TempDir()
	for name, data := range sampleFiles(oldCraft.Add(-time.Hour)) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "notes.md"), []byte("left out"), 0o644)
	s := New(t.TempDir(), "2.27.0", oldCraft)
	if err := s.UseDir(dir); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); !st.Craft {
		t.Fatalf("folder not used: %+v", st)
	}
	if data, inUse := s.CraftFile("Rings.mods.json"); !inUse || data == nil {
		t.Error("craft page from the folder")
	}
	os.Remove(filepath.Join(dir, "craft", "data", "classes.json"))
	if err := New(t.TempDir(), "2.27.0", oldCraft).UseDir(dir); err == nil {
		t.Error("a folder missing classes.json was accepted")
	}
}

func TestParseTakesExpeditionAndLanguageTables(t *testing.T) {
	files := map[string][]byte{
		"expedition/runeshape.json": []byte(`{"built":"2026-12-11","recipes":[{"reward":"X","runes":["a"]}]}`),
		"locale/tr.json":            []byte(`{"lang":"tr","built":"2026-12-11","texts":{"RARITY":["Rarity: ","Nadirlik: "]}}`),
	}
	p, err := Parse(packOf(t, files, nil), "2.27.0")
	if err != nil {
		t.Fatal(err)
	}
	if p.Expedition() == nil || len(p.Locales()) != 1 || p.HasCraft() || p.Guide() != nil {
		t.Fatalf("parts: expedition %v, locales %d", p.Expedition() != nil, len(p.Locales()))
	}
	for name, body := range map[string]string{
		"locale/tr.json":            `{"lang":"de","built":"2026-12-11","texts":{"A":["a","b"]}}`, // name and language differ
		"locale/fr.json":            `{"lang":"fr","texts":{"A":["a","b"]}}`,                      // no build time
		"expedition/runeshape.json": `{"built":"2026-12-11","recipes":[]}`,
	} {
		bad := map[string][]byte{name: []byte(body)}
		if _, err := Parse(packOf(t, bad, nil), "2.27.0"); err == nil {
			t.Errorf("%s %s accepted", name, body)
		}
	}
}

// The fork's campaign guide carries Korean names and notes: a pack's guide,
// however new, never replaces it.
func TestAPacksGuideIsNeverUsed(t *testing.T) {
	before := campaign.Load()
	rel := &release{pack: packOf(t, sampleFiles(newCraft), nil), stamp: time.Now()}
	s := newStore(t, rel.server(t), t.TempDir())
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if campaign.Load() != before {
		t.Error("a downloaded pack's guide replaced the app's own")
	}
	if _, _, ok := campaign.Find("G9_1"); ok {
		t.Error("an area only the pack's guide has is found")
	}
	dir := t.TempDir()
	for name, data := range sampleFiles(newCraft) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, data, 0o644)
	}
	if err := New(t.TempDir(), MergedUpstream, oldCraft).UseDir(dir); err != nil {
		t.Fatal(err)
	}
	if campaign.Load() != before {
		t.Error("a --gamedata folder's guide replaced the app's own")
	}
}

// i18n-ko.json is the fork's own: while a pack's craft tables are in use it
// still comes from the app, even when the pack holds one too.
func TestForkOnlyCraftFilesComeFromTheApp(t *testing.T) {
	files := sampleFiles(newCraft)
	files["craft/data/i18n-ko.json"] = []byte(`{"lang":"ko","from":"pack"}`)
	rel := &release{pack: packOf(t, files, nil), stamp: time.Now()}
	s := newStore(t, rel.server(t), t.TempDir())
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !s.Status().Craft {
		t.Fatal("pack craft tables not in use")
	}
	builtIn := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte("built-in " + req.URL.Path))
	})
	h := s.Middleware(builtIn)
	if code, body := get(t, h, "/craft/data/i18n-ko.json"); code != 200 || body != "built-in /craft/data/i18n-ko.json" {
		t.Errorf("Korean texts: %d %s", code, body)
	}
	if code, _ := get(t, h, "/craft/data/Amulets.mods.json"); code != 404 {
		t.Errorf("a page the pack lacks must still not come from the app: %d", code)
	}
}

// The pack's manifest.json is served with the "ko" entry the fork adds to its
// own, and the craft FS (Well of Souls) gets the fork-only files too.
func TestThePacksManifestKeepsTheAppsKoreanEntry(t *testing.T) {
	own := fstest.MapFS{
		"craft/data/manifest.json": {Data: []byte(`{"built_at_utc":"2026-10-08T12:00:00Z","ko":{"file":"i18n-ko.json"}}`)},
		"craft/data/i18n-ko.json":  {Data: []byte(`{"lang":"ko","from":"app"}`)},
	}
	rel := &release{pack: packOf(t, sampleFiles(newCraft), nil), stamp: time.Now()}
	s := newStore(t, rel.server(t), t.TempDir())
	s.Own = func(name string) ([]byte, error) { return fs.ReadFile(own, "craft/data/"+name) }
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	check := func(where string, raw []byte) {
		var m struct {
			Built string          `json:"built_at_utc"`
			KO    json.RawMessage `json:"ko"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		if m.Built != newCraft.Format(time.RFC3339Nano) || string(m.KO) != `{"file":"i18n-ko.json"}` {
			t.Errorf("%s: %s", where, raw)
		}
	}
	_, body := get(t, s.Middleware(http.NotFoundHandler()), "/craft/data/manifest.json")
	check("served", []byte(body))
	fsys := s.CraftFS(own, "craft/data")
	raw, err := fs.ReadFile(fsys, "craft/data/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	check("craft FS", raw)
	if raw, err := fs.ReadFile(fsys, "craft/data/i18n-ko.json"); err != nil || !strings.Contains(string(raw), `"app"`) {
		t.Errorf("craft FS Korean texts: %s %v", raw, err)
	}
	// An app manifest without the entry leaves the pack's as it is.
	if got := withOwnEntry([]byte(`{"a":1}`), []byte(`{"b":2}`)); string(got) != `{"a":1}` {
		t.Errorf("without an own entry: %s", got)
	}
}

// A pack's min_app is an upstream version: it is compared with the upstream
// release this fork merged, not with the fork's own 0.x version.
func TestMinAppIsComparedWithTheMergedUpstream(t *testing.T) {
	published := packOf(t, sampleFiles(newCraft), func(m *Manifest) { m.MinApp = "2.27.0" })
	if _, err := Parse(published, MergedUpstream); err != nil {
		t.Fatalf("the published pack is refused: %v", err)
	}
	if _, err := Parse(published, "0.2.0"); err == nil {
		t.Error("the fork's own version would accept a pack it should refuse; the test's premise is wrong")
	}
	newer := packOf(t, sampleFiles(newCraft), func(m *Manifest) { m.MinApp = "2.29.0" })
	if _, err := Parse(newer, MergedUpstream); err == nil {
		t.Error("a pack for a newer upstream than the merged one is read")
	}
}

// The manifest's Korean entry is the app's alone: a pack's own never gets
// through, with or without one in the app's manifest.
func TestAPacksKoreanManifestEntryIsDropped(t *testing.T) {
	if got := withOwnEntry([]byte(`{"a":1,"ko":{"file":"theirs.json"}}`), []byte(`{"b":2}`)); string(got) != `{"a":1}` {
		t.Errorf("without an entry of the app's: %s", got)
	}
	if got := withOwnEntry([]byte(`{"a":1,"ko":{"file":"theirs.json"}}`), []byte(`{"ko":{"file":"i18n-ko.json"}}`)); string(got) != `{"a":1,"ko":{"file":"i18n-ko.json"}}` {
		t.Errorf("with the app's entry: %s", got)
	}
	// The app's manifest could not be read: the pack's entry goes all the same.
	if got := withOwnEntry([]byte(`{"a":1,"ko":{"file":"theirs.json"}}`), nil); string(got) != `{"a":1}` {
		t.Errorf("without the app's manifest: %s", got)
	}
}

// A pack can ask for the trade site's lists to be fetched again; one that
// does not asks for nothing, and does not name the field.
func TestPackAsksForTheTradeLists(t *testing.T) {
	asked := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	p, err := Parse(packOf(t, sampleFiles(newCraft), func(m *Manifest) { m.TradeLists = asked }), "2.27.0")
	if err != nil || !p.Manifest.TradeLists.Equal(asked) {
		t.Fatalf("asked %v, pack says %v (%v)", asked, p.Manifest.TradeLists, err)
	}
	if raw := manifestFor(sampleFiles(newCraft), nil); bytes.Contains(raw, []byte("trade_lists")) {
		t.Errorf("a pack that asks for nothing names the field: %s", raw)
	}

	// A folder asks through its own gamedata.json. (The fork never uses a
	// folder's guide, so there is none to put back.)
	dir := t.TempDir()
	for name, data := range sampleFiles(newCraft) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := New(t.TempDir(), "2.27.0", oldCraft)
	if err := s.UseDir(dir); err != nil || !s.TradeLists().IsZero() {
		t.Fatalf("a folder without gamedata.json: %v, asks %v", err, s.TradeLists())
	}
	os.WriteFile(filepath.Join(dir, manifestName), []byte(`{"trade_lists":"2026-12-12T02:00:00Z"}`), 0o644)
	if err := s.UseDir(dir); err != nil || !s.TradeLists().Equal(asked) {
		t.Fatalf("a folder with gamedata.json: %v, asks %v", err, s.TradeLists())
	}
}
