package filter

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A comment in an output lets the next run find the original after the player
// selects our output in game. Never put an absolute user path in a shared filter.
const sourceMarker = "# OpenPoE2 base: "

func sourceComment(path string) (string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	line, _, err := bufio.NewReader(f).ReadLine()
	if err != nil && !errors.Is(err, io.EOF) {
		return "", false, err
	}
	ref, ok := strings.CutPrefix(string(line), sourceMarker)
	return ref, ok, nil
}

func filterFileName(name string) bool {
	return name != "" && filepath.IsLocal(name) && !strings.ContainsAny(name, "/\\:\r\n") && name != "."
}

// relativeSource accepts local .filter files and the extensionless files PoE
// caches in OnlineFilters. A comment from another computer cannot select a
// path outside those locations.
func relativeSource(dir, ref string) string {
	ref = strings.ReplaceAll(ref, "\\", "/")
	parent, name, nested := strings.Cut(ref, "/")
	if nested {
		if !strings.EqualFold(parent, "OnlineFilters") || !filterFileName(name) {
			return ""
		}
		return filepath.Join(dir, "OnlineFilters", name)
	}
	if filterFileName(ref) && strings.EqualFold(filepath.Ext(ref), ".filter") {
		return filepath.Join(dir, ref)
	}
	return ""
}

func regularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// configuredGameFilter reads the last item_filter value in the game's UI section.
func configuredGameFilter(dir string) string {
	if dir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, "poe2_production_Config.ini"))
	if err != nil {
		return ""
	}
	inUI := false
	var selected string
	for _, line := range strings.Split(strings.TrimPrefix(string(raw), "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inUI = strings.EqualFold(line, "[UI]")
		} else if key, value, ok := strings.Cut(line, "="); inUI && ok && strings.EqualFold(strings.TrimSpace(key), "item_filter") {
			selected = strings.Trim(strings.TrimSpace(value), "\"")
		}
	}
	return selected
}

func activeFilterPath(dir, selected string) string {
	refs := []string{selected}
	if filterFileName(selected) && !strings.EqualFold(filepath.Ext(selected), ".filter") {
		refs = []string{"OnlineFilters/" + selected, selected + ".filter"}
	}
	for _, ref := range refs {
		p := relativeSource(dir, ref)
		if p == "" || !regularFile(p) {
			continue
		}
		return p
	}
	return ""
}

// ActiveGameFilterName reports what the game selected, even for an app-generated copy.
func ActiveGameFilterName(dir string) string {
	selected := configuredGameFilter(dir)
	if path := activeFilterPath(dir, selected); path != "" {
		return GameFilterName(path)
	}
	if filterFileName(selected) {
		return selected
	}
	return ""
}

func ActiveGameFilterPath(dir string) string {
	return activeFilterPath(dir, configuredGameFilter(dir))
}

// Pre-marker versions wrote the dynamic block without storing its original.
// Rebuild these files from a fresh base and keep the old file intact.
func originalFilter(path string) string {
	data, err := os.ReadFile(path)
	if err == nil && bytes.Contains(data, []byte("# [[END DYNAMIC LOOT FILTER]]")) && reOldBlock.Match(data) {
		return ""
	}
	return path
}

// SelectedGameFilter resolves a generated selection to its original for a new build.
func SelectedGameFilter(dir string) string {
	p := ActiveGameFilterPath(dir)
	if p == "" {
		return ""
	}
	original, generated, err := sourceComment(p)
	if err != nil {
		return ""
	}
	if !generated {
		return originalFilter(p)
	}
	p = relativeSource(dir, original)
	if p != "" {
		if _, nested, err := sourceComment(p); !nested && (err == nil || errors.Is(err, os.ErrNotExist)) {
			return originalFilter(p)
		}
	}
	return ""
}

func sameFilter(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) {
		return true
	}
	left, err := os.Stat(a)
	right, otherErr := os.Stat(b)
	return err == nil && otherErr == nil && os.SameFile(left, right)
}

// Online filter cache files use opaque IDs; their header contains the name
// shown in the game.
func GameFilterName(path string) string {
	if path == "" {
		return ""
	}
	if strings.EqualFold(filepath.Base(filepath.Dir(path)), "OnlineFilters") {
		if f, err := os.Open(path); err == nil {
			defer f.Close()
			header := bufio.NewScanner(f)
			for i := 0; i < 10 && header.Scan(); i++ {
				if name, ok := strings.CutPrefix(header.Text(), "#name:"); ok && strings.TrimSpace(name) != "" {
					return strings.TrimSpace(name)
				}
			}
		}
	}
	return filepath.Base(path)
}

// Only reuse an existing destination if it was written by this app. Older
// unmarked files and unrelated user filters keep their original bytes.
func OutputPath(dir, name, source string) (string, error) {
	stem := name
	for n := 1; ; n++ {
		path := filepath.Join(dir, stem+".filter")
		_, owned, err := sourceComment(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if !sameFilter(source, path) && (errors.Is(err, os.ErrNotExist) || owned) {
			return path, nil
		}
		stem = name + "-OpenPoE2"
		if n > 1 {
			stem += fmt.Sprintf("-%d", n)
		}
	}
}
