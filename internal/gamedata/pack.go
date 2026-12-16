// Package gamedata loads game data that can change without a new version of
// the app: the craft window's modifier tables and rules, the campaign guide,
// the Runeshape recipe table (Expedition) and the game-language tables. They
// come as one zip from a release of the data repository; the files built into
// the app stay as the fallback whenever no pack is there, a pack is broken or
// it is older than the app's own data.
//
// A pack holds only data (JSON), never code: what the craft engine does with
// a modifier, an omen or a currency stays in the app.
package gamedata

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"poe2filter/internal/campaign"
)

// Schema is the pack layout this app reads; a pack of another schema is
// ignored.
const Schema = 1

// MergedUpstream is the version of upstream MrW Overlay whose game-data code
// this fork has merged. A pack's min_app names an upstream version, so it is
// compared with this, never with the fork's own version (0.x): raise it when
// a newer upstream release is merged.
const MergedUpstream = "2.30.0"

const (
	manifestName = "gamedata.json"
	maxPack      = 64 << 20
	maxFile      = 16 << 20
	maxFiles     = 512

	craftDir       = "craft/data/"
	campaignFile   = "campaign/guide.json"
	expeditionFile = "expedition/runeshape.json"
	localeDir      = "locale/"
)

// craftCore are the craft files a pack with craft data must hold; the
// modifier pages classes.json names must be there too.
var craftCore = []string{"manifest.json", "classes.json", "bases.json", "currency-rules.source.json", "special-currencies.json"}

var fileRE = regexp.MustCompile(`^(craft/data/[A-Za-z0-9_-][A-Za-z0-9_.-]{0,95}\.(json|txt)|campaign/guide\.json|expedition/runeshape\.json|locale/[a-z]{2,3}(-[A-Za-z]{2,4})?\.json)$`)

// Manifest is gamedata.json, the first thing a pack is checked against.
type Manifest struct {
	Schema int       `json:"schema"`
	Built  time.Time `json:"built"`
	// MinApp is the oldest app version that can read the pack's files.
	MinApp string `json:"min_app,omitempty"`
	// TradeLists asks for the trade site's lists (modifiers, items, filters)
	// to be fetched again where the stored copies are older than this time.
	// The site adds a patch's new modifiers and bases over the hours after
	// the patch; lists fetched before that would otherwise stay for a day.
	TradeLists time.Time         `json:"trade_lists,omitzero"`
	Files      map[string]string `json:"files"` // path in the pack → SHA-256 (hex)
}

// Pack is a checked pack.
type Pack struct {
	Manifest   Manifest
	files      map[string][]byte
	craftBuilt time.Time       // the newer of the craft tables' and rules' build times; zero without craft data
	guide      *campaign.Guide // nil without a campaign guide
}

// Expedition is the pack's Runeshape table, or nil.
func (p *Pack) Expedition() []byte { return p.files[expeditionFile] }

// Locales are the pack's game-language tables.
func (p *Pack) Locales() [][]byte {
	var out [][]byte
	for name, data := range p.files {
		if strings.HasPrefix(name, localeDir) {
			out = append(out, data)
		}
	}
	return out
}

// HasCraft tells whether the pack carries the craft tables.
func (p *Pack) HasCraft() bool { return !p.craftBuilt.IsZero() }

// CraftBuilt is when the pack's craft tables were built.
func (p *Pack) CraftBuilt() time.Time { return p.craftBuilt }

// Guide is the pack's campaign guide, or nil. This fork never puts it in
// use: its own guide carries the Korean area names and notes (ko fields)
// that upstream's does not have (see Store.use).
func (p *Pack) Guide() *campaign.Guide { return p.guide }

// CraftFile returns a file of the craft tables by its name in craft/data.
func (p *Pack) CraftFile(name string) ([]byte, bool) {
	if !p.HasCraft() {
		return nil, false
	}
	data, ok := p.files[craftDir+name]
	return data, ok
}

// Parse reads a pack and checks every file against the manifest: nothing
// missing, nothing extra, every hash right, every JSON file readable, and
// each part complete enough to replace the app's own.
func Parse(raw []byte, appVersion string) (*Pack, error) {
	if len(raw) > maxPack {
		return nil, fmt.Errorf("pack is %d bytes", len(raw))
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	if len(zr.File) > maxFiles {
		return nil, fmt.Errorf("pack has %d files", len(zr.File))
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > maxFile {
			return nil, fmt.Errorf("%s is too big", f.Name)
		}
		if _, dup := files[f.Name]; dup {
			return nil, fmt.Errorf("%s is in the pack twice", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxFile+1))
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		if len(data) > maxFile {
			return nil, fmt.Errorf("%s is too big", f.Name)
		}
		files[f.Name] = data
	}
	rawManifest, ok := files[manifestName]
	if !ok {
		return nil, errors.New("no " + manifestName)
	}
	delete(files, manifestName)
	p := &Pack{files: files}
	if err := json.Unmarshal(rawManifest, &p.Manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestName, err)
	}
	m := p.Manifest
	if m.Schema != Schema {
		return nil, fmt.Errorf("pack schema %d, this app reads %d", m.Schema, Schema)
	}
	if m.Built.IsZero() {
		return nil, errors.New("pack has no build time")
	}
	if m.MinApp != "" && olderVersion(appVersion, m.MinApp) {
		return nil, fmt.Errorf("pack needs app %s or later", m.MinApp)
	}
	if len(m.Files) == 0 {
		return nil, errors.New("pack lists no files")
	}
	for name, sum := range m.Files {
		if !fileRE.MatchString(name) {
			return nil, fmt.Errorf("%q is not a game-data file", name)
		}
		data, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("%s is listed but missing", name)
		}
		got := sha256.Sum256(data)
		if !strings.EqualFold(hex.EncodeToString(got[:]), strings.TrimSpace(sum)) {
			return nil, fmt.Errorf("%s does not match its hash", name)
		}
		if strings.HasSuffix(name, ".json") && !json.Valid(data) {
			return nil, fmt.Errorf("%s is not valid JSON", name)
		}
	}
	for name := range files {
		if _, listed := m.Files[name]; !listed {
			return nil, fmt.Errorf("%s is in the pack but not listed", name)
		}
	}
	if err := p.checkCraft(); err != nil {
		return nil, fmt.Errorf("craft: %w", err)
	}
	if raw, ok := files[campaignFile]; ok {
		g, err := campaign.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("campaign: %w", err)
		}
		if g.Built.IsZero() {
			return nil, errors.New("campaign: guide has no build time")
		}
		p.guide = g
	}
	if raw, ok := files[expeditionFile]; ok {
		var t struct {
			Built   string            `json:"built"`
			Recipes []json.RawMessage `json:"recipes"`
		}
		if err := json.Unmarshal(raw, &t); err != nil || len(t.Recipes) == 0 || t.Built == "" {
			return nil, errors.New("expedition: runeshape.json needs a build time and recipes")
		}
	}
	locales := 0
	for name, raw := range files {
		lang, ok := strings.CutPrefix(name, localeDir)
		if !ok {
			continue
		}
		var t struct {
			Lang  string         `json:"lang"`
			Built string         `json:"built"`
			Texts map[string]any `json:"texts"`
		}
		if err := json.Unmarshal(raw, &t); err != nil || t.Lang+".json" != lang || t.Built == "" || len(t.Texts) == 0 {
			return nil, fmt.Errorf("locale: %s needs its language, a build time and texts", name)
		}
		locales++
	}
	if !p.HasCraft() && p.guide == nil && files[expeditionFile] == nil && locales == 0 {
		return nil, errors.New("pack holds no game data")
	}
	return p, nil
}

// checkCraft makes sure craft data, when there is any, is whole: the craft
// window reads every file from one place, so a half pack must not mix with
// the app's own tables.
func (p *Pack) checkCraft() error {
	has := false
	for name := range p.files {
		if strings.HasPrefix(name, craftDir) {
			has = true
			break
		}
	}
	if !has {
		return nil
	}
	for _, name := range craftCore {
		if _, ok := p.files[craftDir+name]; !ok {
			return fmt.Errorf("%s is missing", name)
		}
	}
	built, err := CraftTime(func(name string) ([]byte, error) {
		if data, ok := p.files[craftDir+name]; ok {
			return data, nil
		}
		return nil, fs.ErrNotExist
	})
	if err != nil {
		return err
	}
	var classes struct {
		Classes []struct {
			Variants []struct {
				Page string `json:"page"`
			} `json:"variants"`
		} `json:"classes"`
	}
	if err := json.Unmarshal(p.files[craftDir+"classes.json"], &classes); err != nil {
		return fmt.Errorf("classes.json: %w", err)
	}
	pages := 0
	for _, c := range classes.Classes {
		for _, v := range c.Variants {
			name := craftDir + v.Page + ".mods.json"
			if v.Page == "" || path.Base(name) != v.Page+".mods.json" {
				return fmt.Errorf("classes.json names page %q", v.Page)
			}
			if _, ok := p.files[name]; !ok {
				return fmt.Errorf("%s.mods.json is missing", v.Page)
			}
			pages++
		}
	}
	if pages == 0 {
		return errors.New("classes.json names no pages")
	}
	p.craftBuilt = built
	return nil
}

// CraftTime is when a set of craft files was made: the newer of
// manifest.json's built_at_utc (the tables) and craft-rules.json's "built"
// (the hand-written rules), so a change to either one counts as newer.
func CraftTime(read func(name string) ([]byte, error)) (time.Time, error) {
	raw, err := read("manifest.json")
	if err != nil {
		return time.Time{}, err
	}
	built, err := CraftBuilt(raw)
	if err != nil {
		return time.Time{}, err
	}
	if raw, err := read("craft-rules.json"); err == nil {
		var r struct {
			Built time.Time `json:"built"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return time.Time{}, fmt.Errorf("craft-rules.json: %w", err)
		}
		if r.Built.After(built) {
			built = r.Built
		}
	}
	return built, nil
}

// CraftBuilt reads built_at_utc from a craft manifest.json.
func CraftBuilt(manifest []byte) (time.Time, error) {
	var m struct {
		Built string `json:"built_at_utc"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return time.Time{}, fmt.Errorf("manifest.json: %w", err)
	}
	t, err := time.Parse(time.RFC3339Nano, m.Built)
	if err != nil {
		return time.Time{}, fmt.Errorf("manifest.json built_at_utc: %w", err)
	}
	return t, nil
}

// olderVersion tells whether version a is older than b (a.b.c). A version
// that does not read as one (a developer build) is never older.
func olderVersion(a, b string) bool {
	av, aok := parseVersion(a)
	bv, bok := parseVersion(b)
	if !aok || !bok {
		return false
	}
	for i := range av {
		if av[i] != bv[i] {
			return av[i] < bv[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
