package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/prices"
)

// offlineEngine is an engine over the game folder gameDir with prices on
// hand, so a run asks nothing of the network.
func offlineEngine(t *testing.T, appDir, gameDir string) *Engine {
	t.Helper()
	e := New(Options{Dir: appDir, GameDir: gameDir})
	e.cfg.ExceptionalScan = false
	e.cfg.SharedScan = true
	e.leaguesTried = time.Now()
	if err := prices.Save(e.snapshotPath(), &prices.Snapshot{
		SchemaVersion: prices.SchemaVersion, League: e.cfg.LeagueName, GeneratedAt: time.Now(),
		Rates: prices.Rates{DivineEx: 100}, Currency: []prices.CurrencyPrice{{Name: "Exalted Orb", ValueEx: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	return e
}

func writeGameFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func modTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

// "Make my filter" writes a file of its own beside the game's filter; with
// that file chosen in the game, making it again still starts from the
// original. Restarting the app and refreshing prices leave both files as
// they are.
func TestPersonalFilterStartsFromTheOriginalAndRestartsLeaveFilesAlone(t *testing.T) {
	appDir, gameDir := t.TempDir(), t.TempDir()
	original := filepath.Join(gameDir, "Mine.filter")
	ini := filepath.Join(gameDir, "poe2_production_Config.ini")
	writeGameFile(t, original, "#name:Mine\nShow\n")
	writeGameFile(t, ini, "[UI]\nitem_filter=Mine\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	e := offlineEngine(t, appDir, gameDir)
	if got := filter.ActiveGameFilterName(gameDir); got != "Mine.filter" {
		t.Fatalf("the game's filter shows as %q", got)
	}
	if err := e.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	made := e.State().Last.FilterPath
	if made == "" || made == original || filepath.Dir(made) != gameDir {
		t.Fatalf("made %q beside %q", made, original)
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "#name:Mine\nShow\n" {
		t.Fatal("the original changed")
	}

	// The player picks the result in the game; the original is updated.
	writeGameFile(t, ini, "[UI]\nitem_filter="+strings.TrimSuffix(filepath.Base(made), ".filter")+"\n")
	if got := filter.ActiveGameFilterName(gameDir); got != filepath.Base(made) {
		t.Fatalf("the chosen result shows as %q", got)
	}
	writeGameFile(t, original, "#name:Mine\n# updated upstream\nShow\n")
	if err := e.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(made)
	if err != nil || e.State().Last.FilterPath != made || !strings.Contains(string(data), "# updated upstream") || strings.Count(string(data), "# OpenPoE2 base: ") != 1 {
		t.Fatalf("made again from %q: %v\n%s", e.State().Last.FilterPath, err, data)
	}

	// A price refresh, and a restart followed by one, write no filter.
	old := time.Unix(1_500_000_000, 0)
	for _, p := range []string{made, original} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := offlineEngine(t, appDir, gameDir).run(ctx); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{made, original} {
		if !modTime(t, p).Equal(old) {
			t.Fatalf("%s was written by a refresh", filepath.Base(p))
		}
	}
}
