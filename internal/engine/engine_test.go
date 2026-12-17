package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/neversink"
	"poe2filter/internal/prices"
)

func TestCreatePersonalFilterOnlyOnRequest(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "personal.filter")
	e := New(Options{Dir: dir, OutPath: out, GameDir: dir})
	e.cfg.ExceptionalScan = false
	e.cfg.SharedScan = true
	e.leaguesTried = time.Now()
	// A fresh local base and price snapshot keep the test offline.
	name, err := neversink.FileName(e.cfg.Strictness)
	if err != nil {
		t.Fatal(err)
	}
	if err := prices.WriteFileAtomic(filepath.Join(e.dataDir, "neversink", name), []byte("# fixture\nShow\n")); err != nil {
		t.Fatal(err)
	}
	if err := prices.Save(e.snapshotPath(), &prices.Snapshot{
		SchemaVersion: prices.SchemaVersion, League: e.cfg.LeagueName, GeneratedAt: time.Now(),
		Rates: prices.Rates{DivineEx: 100}, Currency: []prices.CurrencyPrice{{Name: "Exalted Orb", ValueEx: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := e.run(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("background refresh created the personal filter: %v", err)
	}
	if err := e.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(out)
	if err != nil || len(original) == 0 {
		t.Fatalf("manual creation did not write a filter: %v", err)
	}
	old := time.Unix(1_500_000_000, 0)
	if err := os.Chtimes(out, old, old); err != nil {
		t.Fatal(err)
	}
	if err := e.run(ctx); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil || !info.ModTime().Equal(old) || e.State().Last.FilterPath != out {
		t.Fatalf("background refresh replaced or forgot the personal filter: %v", err)
	}
	// A deleted original must not stop prices, or silently rebase a manual build.
	for name, data := range map[string]string{
		"poe2_production_Config.ini": "[UI]\nitem_filter=personal.filter\n",
		"personal.filter":            "# OpenPoE2 base: missing.filter\nShow\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.run(ctx); err != nil {
		t.Fatalf("missing original blocked market refresh: %v", err)
	}
	if err := e.RunOnce(ctx); err == nil || !strings.Contains(err.Error(), "missing.filter") {
		t.Fatalf("expected a missing original error on creation: %v", err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "# OpenPoE2 base: missing.filter\nShow\n" {
		t.Fatal("lost the selected filter or its source reference")
	}
}

func TestRetryDelayBacksOff(t *testing.T) {
	for _, tc := range []struct {
		fails int
		want  time.Duration
	}{
		{1, 5 * time.Minute},
		{2, 10 * time.Minute},
		{3, 20 * time.Minute},
		{4, 30 * time.Minute},
		{9, 30 * time.Minute},
	} {
		if got := retryDelay(tc.fails); got != tc.want {
			t.Errorf("retryDelay(%d) = %v, want %v", tc.fails, got, tc.want)
		}
	}
}

func TestLeaguesNeverTouchTheChoice(t *testing.T) {
	e := &Engine{}
	e.cfg = filter.Config{LeagueName: "Forbidden Rites"}

	// No list fetched yet: the built-in one is offered.
	if got := e.Leagues(); len(got) == 0 || got[0] != filter.DefaultLeagues[0] {
		t.Fatalf("varsayılan liste bekleniyordu, alınan: %v", got)
	}

	// A live list is passed through in the upstream order...
	e.leagues = []string{"Rise of the Abyssal", "Standard"}
	got := e.Leagues()
	if len(got) != 2 || got[0] != "Rise of the Abyssal" {
		t.Fatalf("canlı liste olduğu gibi dönmeli: %v", got)
	}
	// ...and it never rewrites the configured league, listed or not.
	if e.Config().LeagueName != "Forbidden Rites" {
		t.Fatalf("lig seçimi değişmiş: %q", e.Config().LeagueName)
	}

	// The returned slice is a copy: a caller cannot corrupt the cache.
	got[0] = "değiştirildi"
	if e.Leagues()[0] != "Rise of the Abyssal" {
		t.Fatal("Leagues() iç listeyi paylaşıyor")
	}
}

// The panel's "settings changed, update" notice comes from ConfigPending: it
// must clear once the filter matches the settings again, whether by writing
// the filter or by undoing the change, and must not fire for app-only settings.
func TestConfigPendingFollowsTheWrittenFilter(t *testing.T) {
	dir := t.TempDir()
	e := New(Options{Dir: dir})
	if e.State().ConfigPending {
		t.Fatal("pending before any filter was written")
	}
	written := e.Config()
	// What a successful run records.
	if err := os.MkdirAll(e.dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.filterKeyPath(), []byte(written.FilterKey()), 0o644); err != nil {
		t.Fatal(err)
	}
	e = New(Options{Dir: dir}) // the key survives a restart
	if e.State().ConfigPending {
		t.Fatal("pending right after the filter was written")
	}

	changed := written
	changed.MinValue = written.MinValue + 10
	if _, err := e.SetConfig(changed); err != nil {
		t.Fatal(err)
	}
	if !e.State().ConfigPending {
		t.Fatal("a threshold change is not pending")
	}
	if _, err := e.SetConfig(written); err != nil {
		t.Fatal(err)
	}
	if e.State().ConfigPending {
		t.Fatal("still pending after the change was undone")
	}

	appOnly := written
	appOnly.Language = "tr"
	appOnly.AutoUpdateHours = written.AutoUpdateHours + 2
	appOnly.ReloadInGame = !written.ReloadInGame
	if _, err := e.SetConfig(appOnly); err != nil {
		t.Fatal(err)
	}
	if e.State().ConfigPending {
		t.Fatal("an app-only setting asks for a filter update")
	}
}

// Standard stands in for a league without prices of its own, and has no
// stand-in itself.
func TestStandInLeague(t *testing.T) {
	for league, want := range map[string]string{
		"Conquerors of Wraeclast":    "Standard",
		"HC Conquerors of Wraeclast": "Standard",
		"Hardcore":                   "Standard",
		"Standard":                   "",
		" standard ":                 "",
	} {
		if got := standInLeague(league); got != want {
			t.Errorf("%q: %q, want %q", league, got, want)
		}
	}
}

// Prices kept on disk from before a patch that renamed items are shown under
// the new names until the first update of the session, as after it.
func TestStoredPricesUseTheCurrentNames(t *testing.T) {
	dir := t.TempDir()
	e := New(Options{Dir: dir, GameDir: dir})
	if err := prices.Save(e.snapshotPath(), &prices.Snapshot{
		SchemaVersion: prices.SchemaVersion, League: e.cfg.LeagueName, GeneratedAt: time.Now(), Rates: prices.Rates{DivineEx: 100},
		Currency: []prices.CurrencyPrice{{Name: "Crimson Silver", ValueEx: 15}, {Name: "Divine Orb", ValueEx: 100}},
	}); err != nil {
		t.Fatal(err)
	}
	got := e.Prices()
	if got == nil || len(got.Currency) != 2 || got.Currency[0].Name != "Sanguar Oil" || got.Currency[1].Name != "Divine Orb" {
		t.Fatalf("stored prices: %+v", got)
	}
	if found := e.SearchItems("sanguar", 5); len(found) != 1 || found[0].Name != "Sanguar Oil" {
		t.Errorf("search: %+v", found)
	}
}
