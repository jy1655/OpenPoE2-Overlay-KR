package overlay

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSheetStore(t *testing.T) {
	dir := t.TempDir()
	store := NewSheetStore(filepath.Join(dir, "cheatsheets"))
	text, err := store.SaveText("", "  내   메모 ", "1장: 보상\r\n2장: 보상")
	if err != nil || text.Name != "내 메모" || text.Text != "1장: 보상\n2장: 보상" || text.Kind != "text" {
		t.Fatalf("text = %+v, %v", text, err)
	}
	if _, err := store.SaveText(text.ID, "", "바뀜"); err != nil {
		t.Fatal(err)
	}

	png := filepath.Join(dir, "map.png")
	if err := os.WriteFile(png, []byte("\x89PNG\r\n\x1a\nfake"), 0o644); err != nil {
		t.Fatal(err)
	}
	img, err := store.AddImage("", png)
	if err != nil || img.Name != "map" || img.Kind != "image" || !strings.HasSuffix(img.File, ".png") {
		t.Fatalf("image = %+v, %v", img, err)
	}
	url, err := store.ImageDataURL(img.ID)
	if err != nil || !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("data url = %.40q, %v", url, err)
	}
	if _, err := store.AddImage("", filepath.Join(dir, "notes.txt")); !errors.Is(err, ErrSheetImageType) {
		t.Fatalf("text file as image: %v", err)
	}

	list, err := store.List()
	if err != nil || len(list) != 2 || list[0].Text != "바뀜" || list[0].Name != "내 메모" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := store.Delete(img.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cheatsheets", img.File)); !os.IsNotExist(err) {
		t.Fatalf("image file kept: %v", err)
	}
	if _, err := store.ImageDataURL(img.ID); !errors.Is(err, ErrSheetNotFound) {
		t.Fatalf("deleted image: %v", err)
	}
}

// A sheet list that names a file outside the folder is not read.
func TestSheetStoreRefusesPathsOutside(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sheets.json"), []byte(`[{"id":"x","kind":"image","file":"../secret.png"},{"id":"y","kind":"text","text":"ok"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := NewSheetStore(dir).List()
	if err != nil || len(list) != 1 || list[0].ID != "y" {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

// An overlay.json from before the item info and sheet shortcuts gets their
// defaults, unless the player already uses the key.
func TestInfoAndSheetHotkeysArriveWithOldSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(path, []byte(`{"hotkey":"Alt+E","ai_hotkey":"Alt+W","db_hotkey":"Alt+D"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(path)
	if s.InfoHotkey != "" || s.SheetHotkey != "Alt+C" || s.AIHotkey != "Alt+W" {
		t.Fatalf("info %q sheet %q ai %q", s.InfoHotkey, s.SheetHotkey, s.AIHotkey)
	}
	if s.SheetScale != 100 || len(s.SheetIDs) != len(DefaultSheetIDs) {
		t.Fatalf("sheet defaults = %d %v", s.SheetScale, s.SheetIDs)
	}
	if err := os.WriteFile(path, []byte(`{"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.InfoHotkey != "Alt+W" || s.DistinctHotkeys() != nil {
		t.Fatalf("fresh old file: info %q, %v", s.InfoHotkey, s.DistinctHotkeys())
	}
	// A player's empty pick list stays empty.
	if err := os.WriteFile(path, []byte(`{"hotkey":"Alt+E","info_hotkey":"","sheet_ids":[],"sheet_scale":500}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.InfoHotkey != "" || len(s.SheetIDs) != 0 || s.SheetScale != 200 {
		t.Fatalf("explicit: info %q ids %v scale %d", s.InfoHotkey, s.SheetIDs, s.SheetScale)
	}
}
