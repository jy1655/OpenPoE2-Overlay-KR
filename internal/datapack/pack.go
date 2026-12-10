// Package datapack selects a verified, immutable snapshot before data consumers start.
package datapack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"poe2filter/internal/updatesign"
)

//go:embed manifest.json
var embedded []byte

type Dataset struct {
	ID    string   `json:"id"`
	Built string   `json:"built"`
	Game  string   `json:"game"`
	Files []string `json:"files"`
}
type Manifest struct {
	Schema int       `json:"schema"`
	Sets   []Dataset `json:"sets"`
}

var base = func() Manifest {
	var m Manifest
	if err := json.Unmarshal(embedded, &m); err != nil {
		panic(err)
	}
	return m
}()

type snapshot struct {
	id       string
	files    *zip.Reader
	manifest Manifest
}

var active = snapshot{manifest: base}
var tagRE = regexp.MustCompile(`^data-[0-9]{8}$`)

const maxZip = 100 << 20

func Sets() []Dataset { return active.manifest.Sets }

func verify(id string, data, sig []byte) (snapshot, error) {
	var empty snapshot
	if !tagRE.MatchString(id) || len(data) > maxZip {
		return empty, fmt.Errorf("invalid pack ID or size")
	}
	if err := updatesign.VerifyData(string(sig), id, fmt.Sprintf("%x", sha256.Sum256(data))); err != nil {
		return empty, err
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return empty, err
	}
	seen := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		if !fs.ValidPath(f.Name) || strings.Contains(f.Name, "\\") || seen[f.Name] || f.UncompressedSize64 > 64<<20 {
			return empty, fmt.Errorf("invalid pack entry %q", f.Name)
		}
		total += f.UncompressedSize64
		if total > 256<<20 {
			return empty, fmt.Errorf("pack too large")
		}
		seen[f.Name] = true
	}
	raw, err := fs.ReadFile(z, "manifest.json")
	if err != nil {
		return empty, err
	}
	var m Manifest
	if err = json.Unmarshal(raw, &m); err != nil {
		return empty, err
	}
	if m.Schema != 1 || len(m.Sets) != len(base.Sets) {
		return empty, fmt.Errorf("incompatible data manifest")
	}
	allowed := map[string]bool{"manifest.json": true}
	for i, set := range m.Sets {
		spec := base.Sets[i]
		if set.ID != spec.ID || !slices.Equal(set.Files, spec.Files) || !validVersion.MatchString(set.Game) || set.Built < spec.Built || compareVersion(set.Game, spec.Game) < 0 {
			return empty, fmt.Errorf("incompatible dataset %q", set.ID)
		}
		if _, err = time.Parse(time.DateOnly, set.Built); err != nil {
			return empty, err
		}
		for _, pattern := range spec.Files {
			names, err := fs.Glob(z, pattern)
			if err != nil || len(names) == 0 {
				return empty, fmt.Errorf("missing dataset %s", pattern)
			}
			for _, n := range names {
				allowed[n] = true
			}
		}
	}
	for _, f := range z.File {
		if !allowed[f.Name] {
			return empty, fmt.Errorf("unexpected file %s", f.Name)
		}
		raw, e := fs.ReadFile(z, f.Name)
		if e != nil {
			return empty, e
		}
		if len(raw) == 0 || (path.Ext(f.Name) == ".json" && !json.Valid(raw)) {
			return empty, fmt.Errorf("invalid content in %s", f.Name)
		}
	}
	return snapshot{id, z, m}, nil
}

// One file contains the detached base64 signature, a newline, and the original zip.
// A single rename commits the pair; a failed check leaves prior snapshots usable.
func readSnapshot(dir, id string) (snapshot, error) {
	f, err := os.Open(filepath.Join(dir, id+".pack"))
	if err != nil {
		return snapshot{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxZip+129))
	if err != nil {
		return snapshot{}, err
	}
	sig, data, ok := bytes.Cut(b, []byte{'\n'})
	if !ok || len(sig) > 100 {
		return snapshot{}, fmt.Errorf("missing signature")
	}
	return verify(id, data, sig)
}

var workerPath string

func WorkerPath() string { return workerPath }
func LoadWorker(file string) {
	id := strings.TrimSuffix(filepath.Base(file), ".pack")
	if tagRE.MatchString(id) {
		if p, err := readSnapshot(filepath.Dir(file), id); err == nil {
			active = p
		}
	}
}
func Load(dir string) {
	workerPath = ""
	packsDir := filepath.Join(dir, "data-packs")
	entries, _ := os.ReadDir(packsDir)
	active = snapshot{manifest: base}
	for i := len(entries) - 1; i >= 0; i-- {
		id, ok := strings.CutSuffix(entries[i].Name(), ".pack")
		if ok && tagRE.MatchString(id) {
			if pack, err := readSnapshot(packsDir, id); err == nil {
				active = pack
				workerPath = filepath.Join(packsDir, id+".pack")
				return
			}
		}
	}
}

// Decode tries the pack in a fresh value. A schema mismatch must not leave
// partially decoded state mixed into the embedded fallback.
func Decode[T any](name string, embedded []byte, dest *T) error {
	if raw := Bytes(name, nil); raw != nil {
		var value T
		if json.Unmarshal(raw, &value) == nil {
			*dest = value
			return nil
		}
	}
	return json.Unmarshal(embedded, dest)
}

func Bytes(name string, fallback []byte) []byte {
	if active.files != nil {
		if data, err := fs.ReadFile(active.files, name); err == nil {
			return data
		}
	}
	return fallback
}

// Frontend retains the embedded directory tree Wails uses to locate index.html.
type Frontend struct{ fs.FS }

func (f Frontend) Open(name string) (fs.File, error) {
	if active.files != nil {
		if rel, ok := strings.CutPrefix(name, "frontend/dist/"); ok {
			source := "frontend/public/" + rel
			switch rel {
			case "patch-data/modifiers.json":
				source = "frontend/src/lib/regex/modifiers.json"
			case "patch-data/glossary.json":
				source = "docs/ko/glossary.json"
			}
			if file, err := active.files.Open(source); err == nil {
				return file, nil
			}
		}
	}
	return f.FS.Open(name)
}
