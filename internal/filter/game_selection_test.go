package filter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFilterPreservesInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Original.filter")
	const original = "Show\n  Class \"Currency\"\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFilter(path, "# generated", path); err == nil {
		t.Fatal("wrote generated rules over the source filter")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != original {
		t.Fatalf("source changed: %v", err)
	}
}

func TestSelectedGameFilterGoesBackToTheOriginal(t *testing.T) {
	for _, tc := range []struct{ name, selection, file, output string }{
		{"local-stem", "한글 원본", "한글 원본.filter", "한글 원본"},
		{"local-extension", "my.rules.filter", "my.rules.filter", "custom"},
		{"subscription", "id123", "OnlineFilters/id123", "custom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, tc.file)
			write := func(path, data string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			selectFilter := func(name string) {
				write(filepath.Join(dir, "poe2_production_Config.ini"), "\ufeff[UI]\r\nitem_filter="+name+"\r\n[OTHER]\r\nitem_filter=ignored\r\n")
			}
			const first = "#name:Original\nShow\n"
			write(source, first)
			selectFilter(tc.selection)
			if got := SelectedGameFilter(dir); got != source {
				t.Fatalf("selected %q, want %q", got, source)
			}
			if tc.name == "subscription" && GameFilterName(source) != "Original" {
				t.Fatal("subscription name missing")
			}
			occupied := filepath.Join(dir, tc.output+".filter")
			if source != occupied {
				write(occupied, "unrelated filter")
			}
			dest, err := OutputPath(dir, tc.output, source)
			if err != nil || dest == occupied {
				t.Fatalf("output collision: %q %v", dest, err)
			}
			if err := WriteFilter(source, "# generated", dest); err != nil {
				t.Fatal(err)
			}
			selectFilter(filepath.Base(dest))
			if got := ActiveGameFilterName(dir); got != filepath.Base(dest) {
				t.Fatalf("displayed %q, want the selected copy %q", got, filepath.Base(dest))
			}
			if got := SelectedGameFilter(dir); got != source {
				t.Fatalf("output did not resolve to original: %q", got)
			}
			if next, err := OutputPath(dir, tc.output, source); err != nil || next != dest {
				t.Fatalf("unstable output path: %q %v", next, err)
			}
			after, err := os.ReadFile(source)
			if err != nil || string(after) != first {
				t.Fatal("original modified")
			}
			write(source, "# updated upstream\nShow\n")
			if err := WriteFilter(SelectedGameFilter(dir), "# generated again", dest); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(dest)
			if err != nil || !strings.Contains(string(data), "updated upstream") || strings.Count(string(data), sourceMarker) != 1 {
				t.Fatal("did not follow source update")
			}
			if err := os.Remove(source); err != nil {
				t.Fatal(err)
			}
			if got := SelectedGameFilter(dir); got != source {
				t.Fatal("lost original reference during a cache refresh")
			}
		})
	}
}

func TestGameFilterSourceBoundaries(t *testing.T) {
	dir := t.TempDir()
	for _, ref := range []string{"../private.filter", "OnlineFilters/../private", "C:\\outside.filter", "nested/file.filter", "config.ini"} {
		if relativeSource(dir, ref) != "" {
			t.Errorf("invalid reference %q accepted", ref)
		}
	}
	ini := filepath.Join(dir, "poe2_production_Config.ini")
	if err := os.WriteFile(ini, []byte("[UI]\nitem_filter=missing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := SelectedGameFilter(dir); got != "" {
		t.Fatalf("unavailable selection %s", got)
	}
}

func TestLegacyGeneratedSelectionKeepsOriginalAndRefreshesBase(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "auto_updated.filter")
	for _, marker := range []string{"DYNAMIC LOOT FILTER", "DİNAMİK LOOT FİLTRESİ"} {
		legacy := "# NeverSink\n#================\n# [[" + marker + "]]\nShow\n# [[END DYNAMIC LOOT FILTER]]\n"
		if err := os.WriteFile(old, []byte(legacy), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "poe2_production_Config.ini"), []byte("[UI]\nitem_filter=auto_updated\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := SelectedGameFilter(dir); got != "" {
			t.Fatalf("legacy generated file reused as an original: %q", got)
		}
		if ActiveGameFilterName(dir) != "auto_updated.filter" {
			t.Fatal("lost the actual game selection")
		}
		if dest, err := OutputPath(dir, "auto_updated", ""); err != nil || dest == old {
			t.Fatal("old file would be overwritten")
		}
	}
}
