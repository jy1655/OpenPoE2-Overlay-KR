package overlay

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/prices"
)

// Cheat sheets: reference cards shown over the game with a shortcut, as
// Exile UI's cheat-sheet toolkit does (https://github.com/Lailloken/Exile-UI,
// MIT). The app's own sheets ("builtin:keys", "builtin:rewards",
// "builtin:waystone") are drawn by the page from the app's data; the
// player's are kept here: text, or an image file copied into the data
// folder.

// CheatSheet is one of the player's sheets.
type CheatSheet struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is "text" or "image"; File is the image's file name in the
	// sheets folder.
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
	File string `json:"file,omitempty"`
}

// BuiltinSheets are the app's own sheets, by id.
var BuiltinSheets = []string{"builtin:keys", "builtin:rewards", "builtin:waystone"}

// Limits of the player's sheets.
const (
	MaxCheatSheets    = 30
	MaxCheatSheetText = 8000
	MaxCheatSheetName = 60
	// MaxCheatSheetImage is the largest image taken, in bytes: the page
	// gets it whole as a data URL.
	MaxCheatSheetImage = 8 << 20
)

var cheatSheetImageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif",
}

// Errors the sheet editor shows.
var (
	ErrSheetImageType = errors.New("cheat sheet: unsupported image type")
	ErrSheetImageSize = errors.New("cheat sheet: image too large")
	ErrSheetTooMany   = errors.New("cheat sheet: too many sheets")
	ErrSheetNotFound  = errors.New("cheat sheet: not found")
)

// SheetStore keeps the player's sheets in dir (sheets.json and the image
// files).
type SheetStore struct {
	dir string
	mu  sync.Mutex
}

// NewSheetStore keeps sheets in dir.
func NewSheetStore(dir string) *SheetStore { return &SheetStore{dir: dir} }

func (s *SheetStore) indexPath() string { return filepath.Join(s.dir, "sheets.json") }

func (s *SheetStore) load() ([]CheatSheet, error) {
	raw, err := os.ReadFile(s.indexPath())
	if errors.Is(err, os.ErrNotExist) {
		return []CheatSheet{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []CheatSheet
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(c CheatSheet) bool {
		return c.ID == "" || (c.Kind != "text" && c.Kind != "image") || (c.Kind == "image" && !safeSheetFile(c.File))
	}), nil
}

func (s *SheetStore) save(list []CheatSheet) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return prices.WriteFileAtomic(s.indexPath(), raw)
}

// safeSheetFile tells a file name stays in the sheets folder.
func safeSheetFile(name string) bool {
	return name != "" && filepath.Base(name) == name && name != "." && name != ".." && name != "sheets.json" &&
		cheatSheetImageTypes[strings.ToLower(filepath.Ext(name))] != ""
}

func cleanSheetName(name, fallback string) string {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > MaxCheatSheetName {
		name = string(r[:MaxCheatSheetName])
	}
	if name == "" {
		return fallback
	}
	return name
}

func newSheetID() string { return "sheet-" + strconv.FormatInt(time.Now().UnixNano(), 36) }

// List returns the player's sheets.
func (s *SheetStore) List() ([]CheatSheet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// SaveText adds a text sheet (id "") or changes one.
func (s *SheetStore) SaveText(id, name, text string) (CheatSheet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return CheatSheet{}, err
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if r := []rune(text); len(r) > MaxCheatSheetText {
		text = string(r[:MaxCheatSheetText])
	}
	if id == "" {
		if len(list) >= MaxCheatSheets {
			return CheatSheet{}, ErrSheetTooMany
		}
		c := CheatSheet{ID: newSheetID(), Name: cleanSheetName(name, "Sheet"), Kind: "text", Text: text}
		return c, s.save(append(list, c))
	}
	i := slices.IndexFunc(list, func(c CheatSheet) bool { return c.ID == id })
	if i < 0 || list[i].Kind != "text" {
		return CheatSheet{}, ErrSheetNotFound
	}
	list[i].Name, list[i].Text = cleanSheetName(name, list[i].Name), text
	return list[i], s.save(list)
}

// AddImage copies the image at src into the sheets folder as a new sheet.
func (s *SheetStore) AddImage(name, src string) (CheatSheet, error) {
	ext := strings.ToLower(filepath.Ext(src))
	if cheatSheetImageTypes[ext] == "" {
		return CheatSheet{}, ErrSheetImageType
	}
	info, err := os.Stat(src)
	if err != nil {
		return CheatSheet{}, err
	}
	if info.Size() > MaxCheatSheetImage {
		return CheatSheet{}, ErrSheetImageSize
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return CheatSheet{}, err
	}
	if len(list) >= MaxCheatSheets {
		return CheatSheet{}, ErrSheetTooMany
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return CheatSheet{}, err
	}
	c := CheatSheet{ID: newSheetID(), Kind: "image"}
	c.File = c.ID + ext
	c.Name = cleanSheetName(name, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
	if err := copyLimited(src, filepath.Join(s.dir, c.File), MaxCheatSheetImage); err != nil {
		return CheatSheet{}, err
	}
	if err := s.save(append(list, c)); err != nil {
		_ = os.Remove(filepath.Join(s.dir, c.File))
		return CheatSheet{}, err
	}
	return c, nil
}

func copyLimited(src, dst string, limit int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = ErrSheetImageSize
	}
	if err != nil {
		_ = os.Remove(dst)
	}
	return err
}

// Delete forgets a sheet and removes its image.
func (s *SheetStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(c CheatSheet) bool { return c.ID == id })
	if i < 0 {
		return nil
	}
	c := list[i]
	if err := s.save(slices.Delete(list, i, i+1)); err != nil {
		return err
	}
	if c.Kind == "image" && safeSheetFile(c.File) {
		_ = os.Remove(filepath.Join(s.dir, c.File))
	}
	return nil
}

// ImageDataURL returns a sheet's image as a data URL for the page.
func (s *SheetStore) ImageDataURL(id string) (string, error) {
	s.mu.Lock()
	list, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(list, func(c CheatSheet) bool { return c.ID == id && c.Kind == "image" })
	if i < 0 {
		return "", ErrSheetNotFound
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, list[i].File))
	if err != nil {
		return "", err
	}
	if len(raw) > MaxCheatSheetImage {
		return "", ErrSheetImageSize
	}
	mime := cheatSheetImageTypes[strings.ToLower(filepath.Ext(list[i].File))]
	return fmt.Sprintf("data:%s;base64,%s", mime, base64.StdEncoding.EncodeToString(raw)), nil
}
