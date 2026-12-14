package gamedata

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	"poe2filter/internal/useragent"
)

const (
	DefaultRepo = "kadircelebi/poe2-filtre-data"
	DefaultTag  = "gamedata"
	AssetName   = "gamedata.zip"

	// CheckEvery is how often the release is looked at.
	CheckEvery = time.Hour
)

// Status is what the app can show about the pack.
type Status struct {
	BuiltMs   int64  `json:"builtMs,omitempty"` // the pack's build time; 0 without a pack
	Craft     bool   `json:"craft"`             // the craft window reads the pack's tables
	CheckedMs int64  `json:"checkedMs,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Store keeps the downloaded pack in Dir and says which of its parts are in
// use: a part is used only when it is newer than the app's own.
type Store struct {
	Dir  string
	Repo string
	Tag  string
	API  string // https://api.github.com (tests override it)
	HTTP *http.Client
	// OnChange is called (outside the store's lock) whenever the pack in use
	// changes, with the new one or nil: the Expedition and language tables
	// are put in place by their own packages, which compare build times.
	OnChange func(*Pack)
	// Own reads a file of the app's own craft/data (nil: none). While the
	// pack's craft tables are in use, the files only this fork has still
	// come from there (forkOnly, and manifest.json's "ko" entry).
	Own func(name string) ([]byte, error)

	appVersion   string
	craftBuiltIn time.Time

	mu      sync.RWMutex
	pack    *Pack
	craftOn bool
	gen     int
	status  Status
}

// New makes a store; craftBuiltIn is when the app's own craft tables were
// built (zero when unknown: a pack's tables are then always newer).
// appVersion is what a pack's min_app is compared with: in this fork,
// MergedUpstream.
func New(dir, appVersion string, craftBuiltIn time.Time) *Store {
	return &Store{Dir: dir, Repo: DefaultRepo, Tag: DefaultTag, API: "https://api.github.com",
		HTTP: &http.Client{Timeout: 2 * time.Minute}, appVersion: appVersion, craftBuiltIn: craftBuiltIn}
}

func (s *Store) packPath() string  { return filepath.Join(s.Dir, AssetName) }
func (s *Store) stampPath() string { return s.packPath() + ".stamp" }

// Open uses the pack downloaded before, if it still checks out; a broken one
// is removed so the next look at the release fetches it again.
func (s *Store) Open() {
	raw, err := os.ReadFile(s.packPath())
	if err != nil {
		return
	}
	p, err := Parse(raw, s.appVersion)
	if err != nil {
		log.Printf("gamedata: stored pack: %v", err)
		s.remove()
		return
	}
	s.use(p)
}

// Run looks at the release now and then every CheckEvery until ctx ends.
func (s *Store) Run(ctx context.Context) {
	for {
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			log.Printf("gamedata: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(CheckEvery):
		}
	}
}

type releaseAsset struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	UpdatedAt time.Time `json:"updated_at"`
	URL       string    `json:"browser_download_url"`
	Digest    string    `json:"digest"`
}

// Refresh downloads the release's pack when it changed. A network failure or
// a pack that does not check out keeps what is in use; a release without a
// pack takes the downloaded one away, so the app's own data is used again.
func (s *Store) Refresh(ctx context.Context) (err error) {
	defer func() {
		s.mu.Lock()
		if err != nil {
			s.status.Error = err.Error()
		} else {
			s.status.Error = ""
			s.status.CheckedMs = time.Now().UnixMilli()
		}
		s.mu.Unlock()
	}()
	raw, code, err := s.get(ctx, fmt.Sprintf("%s/repos/%s/releases/tags/%s", strings.TrimRight(s.API, "/"), s.Repo, s.Tag), 1<<20)
	if code == http.StatusNotFound {
		return nil // nothing published yet
	}
	if err != nil {
		return err
	}
	var rel struct {
		Assets []releaseAsset `json:"assets"`
	}
	if err := json.Unmarshal(raw, &rel); err != nil {
		return fmt.Errorf("release list: %w", err)
	}
	var asset *releaseAsset
	for i := range rel.Assets {
		if rel.Assets[i].Name == AssetName {
			asset = &rel.Assets[i]
		}
	}
	if asset == nil {
		if s.current() != nil {
			log.Printf("gamedata: the release has no pack, back to the built-in data")
			s.remove()
			s.use(nil)
		}
		return nil
	}
	if asset.Size <= 0 || asset.Size > maxPack || !strings.HasPrefix(asset.URL, "https://") {
		return fmt.Errorf("pack asset: size %d", asset.Size)
	}
	stamp := asset.UpdatedAt.UTC().Format(time.RFC3339) + " " + fmt.Sprint(asset.Size)
	if old, err := os.ReadFile(s.stampPath()); err == nil && string(old) == stamp && s.current() != nil {
		return nil
	}
	data, _, err := s.get(ctx, asset.URL, maxPack)
	if err != nil {
		return err
	}
	if int64(len(data)) != asset.Size {
		return fmt.Errorf("pack: got %d bytes, want %d", len(data), asset.Size)
	}
	if want := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(asset.Digest)), "sha256:"); want != "" {
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != want {
			return errors.New("pack does not match the release's digest")
		}
	}
	p, err := Parse(data, s.appVersion)
	if err != nil {
		return fmt.Errorf("pack: %w", err)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	if err := writeAtomic(s.packPath(), data); err != nil {
		return err
	}
	_ = os.WriteFile(s.stampPath(), []byte(stamp), 0o644)
	s.use(p)
	log.Printf("gamedata: pack built %s in use (craft %v)",
		p.Manifest.Built.UTC().Format(time.RFC3339), s.Status().Craft)
	return nil
}

func (s *Store) get(ctx context.Context, url string, limit int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", useragent.Value())
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("%s: HTTP %d", strings.SplitN(url, "?", 2)[0], resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("answer is too big")
	}
	return data, resp.StatusCode, err
}

func writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".gamedata-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func (s *Store) remove() {
	_ = os.Remove(s.packPath())
	_ = os.Remove(s.stampPath())
}

func (s *Store) current() *Pack {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pack
}

// TradeLists is the time the pack in use wants the trade site's lists to be
// newer than; zero without a pack, and when the pack asks for nothing.
func (s *Store) TradeLists() time.Time {
	if p := s.current(); p != nil {
		return p.Manifest.TradeLists
	}
	return time.Time{}
}

// use puts p (or nothing) in place; each part only when newer than the app's.
// A pack's campaign guide is never used: the fork's guide (built in, or from
// its signed data pack) carries the Korean names and notes upstream's lacks.
func (s *Store) use(p *Pack) {
	craftOn := p != nil && p.HasCraft() && p.CraftBuilt().After(s.craftBuiltIn)
	s.mu.Lock()
	s.pack, s.craftOn = p, craftOn
	s.gen++
	s.status.Craft, s.status.BuiltMs = craftOn, 0
	if p != nil {
		s.status.BuiltMs = p.Manifest.Built.UnixMilli()
	}
	s.mu.Unlock()
	if s.OnChange != nil {
		s.OnChange(p)
	}
}

// Status reports the pack in use.
func (s *Store) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// Generation changes each time the data in use changes.
func (s *Store) Generation() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.gen
}

// CraftFile returns a craft file from the pack, when the pack's tables are
// in use. ok with nil data means the pack is in use but has no such file.
func (s *Store) CraftFile(name string) (data []byte, inUse bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.craftOn {
		return nil, false
	}
	data, _ = s.pack.CraftFile(name)
	return data, true
}

// forkOnly are the craft files only this fork has (the Korean texts, built
// by build/craft/build_ko.py): they always come from the app's own data,
// whatever a pack holds. The craft window checks each Korean modifier text
// against the row it is shown for (gametext.mjs), so a pack's changed row
// falls back to its English text.
var forkOnly = map[string]bool{"i18n-ko.json": true}

// ownKey is the entry this fork adds to the craft manifest.json (the Korean
// texts' provenance); a pack's manifest is served with the app's one.
const ownKey = "ko"

// withOwnEntry is a pack's manifest.json with the app's own "ko" entry put
// in; the pack's manifest as it is when either one does not read.
func withOwnEntry(pack, own []byte) []byte {
	var m map[string]json.RawMessage
	if json.Unmarshal(pack, &m) != nil || m == nil {
		return pack
	}
	// The entry is the app's alone: a pack's own one never gets through.
	delete(m, ownKey)
	var o map[string]json.RawMessage
	if json.Unmarshal(own, &o) == nil && o[ownKey] != nil {
		m[ownKey] = o[ownKey]
	}
	out, err := json.Marshal(m)
	if err != nil {
		return pack
	}
	return out
}

// CraftFS gives the craft tables in use under dir: the pack's when it is in
// use, with base's fork-only files and manifest entry; otherwise base's own.
func (s *Store) CraftFS(base fs.FS, dir string) fs.FS {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.craftOn {
		return base
	}
	own := func(name string) ([]byte, error) {
		if base == nil {
			return nil, fs.ErrNotExist
		}
		return fs.ReadFile(base, path.Join(dir, name))
	}
	m := fstest.MapFS{}
	for name, data := range s.pack.files {
		if rest, ok := strings.CutPrefix(name, craftDir); ok && !forkOnly[rest] {
			if rest == "manifest.json" {
				mine, _ := own(rest) // unreadable: the pack's entry still goes
				data = withOwnEntry(data, mine)
			}
			m[path.Join(dir, rest)] = &fstest.MapFile{Data: data, Mode: 0o444}
		}
	}
	for name := range forkOnly {
		if data, err := own(name); err == nil {
			m[path.Join(dir, name)] = &fstest.MapFile{Data: data, Mode: 0o444}
		}
	}
	return m
}

// Middleware answers the craft window's requests for its tables from the
// pack while the pack's tables are in use; everything else passes on, the
// fork-only files too. A table the pack lacks is not taken from the app.
func (s *Store) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		name, ok := strings.CutPrefix(req.URL.Path, "/craft/data/")
		if !ok || name == "" || strings.Contains(name, "/") || forkOnly[name] || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
			next.ServeHTTP(rw, req)
			return
		}
		data, inUse := s.CraftFile(name)
		if !inUse {
			next.ServeHTTP(rw, req)
			return
		}
		if data == nil {
			http.NotFound(rw, req)
			return
		}
		if name == "manifest.json" {
			var mine []byte
			if s.Own != nil {
				mine, _ = s.Own(name) // unreadable: the pack's entry still goes
			}
			data = withOwnEntry(data, mine)
		}
		ctype := "application/json"
		if strings.HasSuffix(name, ".txt") {
			ctype = "text/plain; charset=utf-8"
		}
		rw.Header().Set("Content-Type", ctype)
		rw.Header().Set("Cache-Control", "no-store")
		if req.Method == http.MethodHead {
			return
		}
		_, _ = rw.Write(data)
	})
}

// UseDir reads a folder laid out like a pack (craft/data/…,
// campaign/guide.json) and uses it whatever its build times, for trying out
// data before it is published. The folder gets the same checks as a pack;
// its campaign guide is not used either (see use).
func (s *Store) UseDir(dir string) error {
	files := map[string][]byte{}
	sums := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !fileRE.MatchString(name) {
			return nil // anything else in the folder is left out
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		files[name], sums[name] = data, hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("no craft/data or campaign/guide.json files")
	}
	m := Manifest{Schema: Schema, Built: time.Now().UTC(), Files: sums}
	// The folder's own gamedata.json can ask for the trade site's lists,
	// as a pack does; the rest of it is made anew.
	if own, err := os.ReadFile(filepath.Join(dir, manifestName)); err == nil {
		var asked Manifest
		if json.Unmarshal(own, &asked) == nil {
			m.TradeLists = asked.TradeLists
		}
	}
	raw, err := zipFiles(m, files)
	if err != nil {
		return err
	}
	p, err := Parse(raw, s.appVersion)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.pack, s.craftOn = p, p.HasCraft()
	s.gen++
	s.status = Status{BuiltMs: p.Manifest.Built.UnixMilli(), Craft: s.craftOn}
	log.Printf("gamedata: using folder %s (craft %v)", dir, s.craftOn)
	s.mu.Unlock()
	if s.OnChange != nil {
		s.OnChange(p)
	}
	return nil
}

func zipFiles(m Manifest, files map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	w, err := zw.Create(manifestName)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
