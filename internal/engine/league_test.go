package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/neversink"
	"poe2filter/internal/prices"
)

// serveLeagues makes refreshLeagues see list, and lets it fetch right away.
func serveLeagues(t *testing.T, e *Engine, list ...string) {
	t.Helper()
	prev := fetchLeagues
	fetchLeagues = func(context.Context, *http.Client, string) ([]string, error) { return list, nil }
	t.Cleanup(func() { fetchLeagues = prev })
	e.leagueMu.Lock()
	e.leaguesAt, e.leaguesTried = time.Time{}, time.Time{}
	e.leagueMu.Unlock()
}

func TestAutomaticLeagueFollowsANewLeague(t *testing.T) {
	e := newTestEngine(t)
	var notes []string
	e.opt.Notify = func(title, _ string) { notes = append(notes, title) }
	if cfg := e.Config(); !cfg.LeagueAuto {
		t.Fatal("a fresh install should follow the current league")
	}

	serveLeagues(t, e, "Forbidden Rites", "HC Forbidden Rites", "Runes of Aldur", "Standard")
	if e.refreshLeagues(context.Background()) || e.Config().LeagueName != "Forbidden Rites" {
		t.Fatalf("same league should not switch: %q", e.Config().LeagueName)
	}

	serveLeagues(t, e, "Next League", "HC Next League", "Forbidden Rites", "Runes of Aldur", "Standard")
	if !e.refreshLeagues(context.Background()) {
		t.Fatal("a new league should switch")
	}
	if got := e.Config().LeagueName; got != "Next League" {
		t.Fatalf("league = %q", got)
	}
	// A window still holding the old league must not move it back.
	stale := e.Config()
	stale.LeagueName = "Forbidden Rites"
	if saved, _ := e.SetConfig(stale); saved.LeagueName != "Next League" {
		t.Fatalf("stale save moved the league to %q", saved.LeagueName)
	}
	if len(notes) != 0 {
		t.Fatalf("the switch itself should not notify (the filter update does): %v", notes)
	}
}

// A league picked by hand during the season (an event league here) stays when
// it leaves the list, and that is announced once.
func TestHandPickedLeagueStaysAndIsAnnouncedOnce(t *testing.T) {
	e := newTestEngine(t)
	var notes []string
	e.opt.Notify = func(title, _ string) { notes = append(notes, title) }
	serveLeagues(t, e, "Next League", "HC Next League", "Event", "Standard")
	e.refreshLeagues(context.Background())
	if _, err := e.PickLeague("Event", false); err != nil {
		t.Fatal(err)
	}

	serveLeagues(t, e, "Next League", "HC Next League", "Standard")
	if e.refreshLeagues(context.Background()) {
		t.Fatal("a league picked by hand this season must not switch")
	}
	if got := e.Config().LeagueName; got != "Event" {
		t.Fatalf("league = %q", got)
	}
	serveLeagues(t, e, "Next League", "HC Next League", "Standard")
	e.refreshLeagues(context.Background())
	if len(notes) != 1 {
		t.Fatalf("an ended league should be announced once, got %v", notes)
	}

	// Choosing Automatic again takes the current league at once.
	if saved, _ := e.PickLeague("", true); saved.LeagueName != "Next League" || saved.LeagueSeason != "" {
		t.Fatalf("automatic = %q", saved.LeagueName)
	}
}

func TestAutoLeagueBetweenSeasons(t *testing.T) {
	e := newTestEngine(t)
	serveLeagues(t, e, "Standard", "Hardcore")
	e.refreshLeagues(context.Background())
	if league := e.Config().LeagueName; league != "Standard" {
		t.Errorf("between seasons got %q, want Standard", league)
	}
	serveLeagues(t, e, "New Season", "HC New Season", "Standard", "Hardcore")
	e.refreshLeagues(context.Background())
	if league := e.Config().LeagueName; league != "New Season" {
		t.Errorf("after launch got %q, want New Season", league)
	}
}

func TestAutoLeagueRepairsOldCacheAtStartup(t *testing.T) {
	e := newTestEngine(t)
	if err := os.MkdirAll(e.dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := []byte(`{"leagues":["Standard","Hardcore"],"auto":"Forbidden Rites"}`)
	if err := os.WriteFile(e.leaguesPath(), old, 0o644); err != nil {
		t.Fatal(err)
	}
	restarted := New(e.opt)
	if got := restarted.Config(); !got.LeagueAuto || got.LeagueName != "Standard" {
		t.Errorf("cached automatic league = %q, auto=%v", got.LeagueName, got.LeagueAuto)
	}
}

func TestOldConfigOnTheDefaultLeagueBecomesAutomatic(t *testing.T) {
	for _, tc := range []struct {
		league string
		auto   bool
	}{{"Forbidden Rites", true}, {"HC Forbidden Rites", false}, {"Standard", false}} {
		dir := t.TempDir()
		data := []byte(`{"league_name":"` + tc.league + `","min_value":5}`)
		if err := os.WriteFile(filepath.Join(dir, "config.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		e := New(Options{Dir: dir})
		if got := e.Config(); got.LeagueAuto != tc.auto || got.LeagueName != tc.league {
			t.Errorf("%s: auto=%v league=%q", tc.league, got.LeagueAuto, got.LeagueName)
		}
		// Saved and read back, the choice stays.
		if got := filter.LoadConfig(filepath.Join(dir, "config.json")); got.LeagueAuto != tc.auto {
			t.Errorf("%s: after save auto=%v", tc.league, got.LeagueAuto)
		}
	}
}

func TestAutomaticLeagueFallsBackToStandardBetweenLeagues(t *testing.T) {
	e := newTestEngine(t)
	serveLeagues(t, e, "Forbidden Rites", "HC Forbidden Rites", "Standard", "Hardcore")
	e.refreshLeagues(context.Background())
	if got := e.Config().LeagueName; got != "Forbidden Rites" {
		t.Fatalf("league = %q", got)
	}

	serveLeagues(t, e, "Standard", "Hardcore")
	if !e.refreshLeagues(context.Background()) {
		t.Fatal("an ended league should switch to Standard")
	}
	if cfg := e.Config(); cfg.LeagueName != "Standard" || !cfg.LeagueAuto {
		t.Fatalf("league = %q auto=%v", cfg.LeagueName, cfg.LeagueAuto)
	}

	serveLeagues(t, e, "Next League", "HC Next League", "Standard", "Hardcore")
	if !e.refreshLeagues(context.Background()) {
		t.Fatal("the next league should take over from Standard")
	}
	if got := e.Config().LeagueName; got != "Next League" {
		t.Fatalf("league = %q", got)
	}
}

func TestSavedEndedLeagueIsFetchedAgainAtOnce(t *testing.T) {
	for _, tc := range []struct {
		auto  string
		stale bool
	}{{"Forbidden Rites", true}, {"Standard", false}} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
			t.Fatal(err)
		}
		data := []byte(`{"fetched_at":"` + time.Now().Format(time.RFC3339) + `","leagues":["Standard","Hardcore"],"auto":"` + tc.auto + `"}`)
		if err := os.WriteFile(filepath.Join(dir, "data", "leagues.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		e := New(Options{Dir: dir})
		if got := e.Leagues(); len(got) != 2 {
			t.Fatalf("%s: saved list not loaded: %v", tc.auto, got)
		}
		if got := e.leagueListStale(); got != tc.stale {
			t.Errorf("%s: stale = %v, want %v", tc.auto, got, tc.stale)
		}
	}
}

// seedOldLeague writes what version 0.2.1 left on a PC whose league was
// picked by hand before the season: the config and three profiles on
// Standard, and a league list that already holds the new league.
func seedOldLeague(t *testing.T, dir string, fetched time.Time) {
	t.Helper()
	cfg := filter.DefaultConfig()
	cfg.LeagueName, cfg.LeagueAuto = "Standard", false
	if err := cfg.Save(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal(err)
	}
	st := profileStore{Version: ProfileShareVersion, Active: "Campaign 2"}
	for _, name := range []string{"Default", "Campaign", "Campaign 2"} {
		st.Profiles = append(st.Profiles, Profile{Name: name, Config: cfg})
	}
	lc := leagueCache{FetchedAt: fetched, Auto: "Conquerors of Wraeclast",
		Leagues: []string{"Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore"}}
	for path, v := range map[string]any{filepath.Join(dir, "profiles.json"): st, filepath.Join(dir, "data", "leagues.json"): lc} {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := prices.WriteFileAtomic(path, data); err != nil {
			t.Fatal(err)
		}
	}
}

// offlineRun gives the engine a base filter and prices on disk, so a run
// needs no network, and returns a context no request can use.
func offlineRun(t *testing.T, e *Engine) context.Context {
	t.Helper()
	e.leaguesTried = time.Now()
	name, err := neversink.FileName(e.cfg.Strictness)
	if err != nil {
		t.Fatal(err)
	}
	if err := prices.WriteFileAtomic(filepath.Join(e.dataDir, "neversink", name), []byte("# fixture\nShow\n")); err != nil {
		t.Fatal(err)
	}
	if err := prices.Save(e.snapshotPath(), &prices.Snapshot{
		SchemaVersion: prices.SchemaVersion, League: "Conquerors of Wraeclast", GeneratedAt: time.Now(),
		Rates: prices.Rates{DivineEx: 100}, Currency: []prices.CurrencyPrice{{Name: "Exalted Orb", ValueEx: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

// A league picked by hand between seasons (Standard, the only market then)
// used to stay through the next league's launch, in the saved profiles too:
// every price shown was Standard's. The run moves it, on disk as well, and
// says so once. Written against what 0.2.1 exposes, so it fails there.
func TestRunMovesALeagueLeftFromBeforeTheSeason(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	var notes []string
	e := New(Options{Dir: dir, OutPath: filepath.Join(dir, "personal.filter"), GameDir: dir,
		Notify: func(title, _ string) { notes = append(notes, title) }})
	if err := e.RunOnce(offlineRun(t, e)); err != nil {
		t.Fatal(err)
	}
	if got := filter.LoadConfig(filepath.Join(dir, "config.json")); got.LeagueName != "Conquerors of Wraeclast" || !got.LeagueAuto {
		t.Errorf("saved league = %q auto=%v", got.LeagueName, got.LeagueAuto)
	}
	for _, p := range e.loadProfiles().Profiles {
		if p.Config.LeagueName != "Conquerors of Wraeclast" || !p.Config.LeagueAuto {
			t.Errorf("profile %q kept %q auto=%v", p.Name, p.Config.LeagueName, p.Config.LeagueAuto)
		}
	}
	if len(notes) != 1 {
		t.Errorf("one notification for the move and the filter, got %v", notes)
	}
	// A second run has nothing left to move or to say.
	if err := e.run(offlineRun(t, e)); err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Errorf("a later run announced again: %v", notes)
	}
}

// A league list that is old, or was never fetched, does not say which league
// is current: nothing moves until one is fetched.
func TestLeagueStaysWithoutAConfirmedList(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now().Add(-3*leagueListTrust))
	e := New(Options{Dir: dir})
	if moved, err := e.adoptCurrentLeague(); moved || err != nil || e.Config().LeagueName != "Standard" {
		t.Fatalf("an old list moved the league: %v %v %q", moved, err, e.Config().LeagueName)
	}
	fresh := newTestEngine(t)
	if _, err := fresh.PickLeague("Standard", false); err != nil {
		t.Fatal(err)
	}
	if moved, _ := fresh.adoptCurrentLeague(); moved || fresh.Config().LeagueName != "Standard" {
		t.Fatal("no league list at all moved the league")
	}
}

// A league picked by hand under the current league is a choice: it stays,
// over a restart and in a profile, until the next season.
func TestLeaguePickedUnderTheCurrentLeagueStays(t *testing.T) {
	e := newTestEngine(t)
	serveLeagues(t, e, "Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore")
	e.refreshLeagues(context.Background())
	if _, err := e.PickLeague("Standard", false); err != nil {
		t.Fatal(err)
	}
	if err := e.SaveProfileAs("Standard farm"); err != nil {
		t.Fatal(err)
	}
	if moved, _ := e.adoptCurrentLeague(); moved || e.Config().LeagueName != "Standard" {
		t.Fatalf("a pick made this season moved to %q", e.Config().LeagueName)
	}
	restarted := New(e.opt)
	if moved, _ := restarted.adoptCurrentLeague(); moved || restarted.Config().LeagueName != "Standard" {
		t.Fatalf("after a restart the pick moved to %q", restarted.Config().LeagueName)
	}
	// Its prices still say whose they are; the current league's do not.
	if restarted.LeagueNote("Standard") != "Standard" || restarted.LeagueNote("HC Conquerors of Wraeclast") != "" {
		t.Error("league notes of a kept pick")
	}
	// An ordinary save of the same settings keeps it too.
	if saved, _ := restarted.SetConfig(restarted.Config()); saved.LeagueName != "Standard" || saved.LeagueAuto {
		t.Fatalf("saving the settings moved the pick to %q", saved.LeagueName)
	}

	// An event league that opens mid-season and is listed first becomes the
	// current league for Automatic; a choice made this season stays.
	serveLeagues(t, restarted, "Gauntlet", "Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore")
	if restarted.refreshLeagues(context.Background()) || restarted.Config().LeagueName != "Standard" {
		t.Fatalf("an event league undid this season's pick: %q", restarted.Config().LeagueName)
	}

	// The season over, its league leaves the list.
	serveLeagues(t, restarted, "Next League", "HC Next League", "Standard", "Hardcore")
	if !restarted.refreshLeagues(context.Background()) || restarted.Config().LeagueName != "Next League" {
		t.Fatalf("a new season should start on the new league, got %q", restarted.Config().LeagueName)
	}
	for _, p := range restarted.loadProfiles().Profiles {
		if p.Config.LeagueName != "Next League" {
			t.Errorf("profile %q stayed on %q", p.Name, p.Config.LeagueName)
		}
	}
}

// Settings that still hold the old league, from a window opened before the
// move or from a profile saved before the season, cannot bring it back.
func TestOldLeagueDoesNotComeBack(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	e := New(Options{Dir: dir})
	stale := e.Config()
	if moved, err := e.adoptCurrentLeague(); !moved || err != nil {
		t.Fatalf("moved=%v err=%v", moved, err)
	}
	if saved, _ := e.SetConfig(stale); saved.LeagueName != "Conquerors of Wraeclast" || !saved.LeagueAuto {
		t.Errorf("a window's older settings put %q back", saved.LeagueName)
	}
	// A profile that could not be rewritten with the rest moves when it is
	// switched to.
	st := e.loadProfiles()
	st.Profiles[1].Config.LeagueName, st.Profiles[1].Config.LeagueAuto = "Standard", false
	if err := e.saveProfiles(st); err != nil {
		t.Fatal(err)
	}
	cfg, err := e.SwitchProfile(st.Profiles[1].Name)
	if err != nil {
		t.Fatal(err)
	}
	if saved, _ := e.SetConfig(cfg); saved.LeagueName != "Conquerors of Wraeclast" || !saved.LeagueAuto {
		t.Errorf("switching to an old profile put %q back", saved.LeagueName)
	}
}

// When the settings cannot be saved the run fails, to be tried again, and
// the profiles are not left ahead of the league in force. A one-shot run
// does not start the scanner because the league moved.
func TestLeagueMoveThatCannotBeSaved(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	e := New(Options{Dir: dir})
	e.cfg.ExceptionalScan, e.cfg.SharedScan = true, false
	_ = e.cfg.Save(e.configPath())
	e.ensureScanner(false)
	// A folder where the settings file goes makes the save fail.
	if err := os.Remove(e.configPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(e.configPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	if moved, err := e.adoptCurrentLeague(); moved || err == nil {
		t.Fatalf("moved=%v err=%v", moved, err)
	}
	if e.Config().LeagueName != "Standard" {
		t.Errorf("league in force = %q after a failed save", e.Config().LeagueName)
	}
	for _, p := range e.loadProfiles().Profiles {
		if p.Config.LeagueName != "Standard" {
			t.Errorf("profile %q moved ahead of the settings", p.Name)
		}
	}
	if err := e.run(offlineRun(t, e)); err == nil {
		t.Error("the run reported success though the league could not be saved")
	}
	if err := os.Remove(e.configPath()); err != nil {
		t.Fatal(err)
	}
	if moved, err := e.adoptCurrentLeague(); !moved || err != nil {
		t.Fatalf("retry: moved=%v err=%v", moved, err)
	}
	e.scanMu.Lock()
	scanning := e.scanCancel != nil
	e.scanMu.Unlock()
	if scanning {
		t.Error("a one-shot engine started scanning when the league moved")
	}
}

// A run with nothing to move saves nothing: it must not need the settings
// file to be writable just to refresh the prices.
func TestRunWithNoLeagueToMoveSavesNothing(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	e := New(Options{Dir: dir})
	if _, err := e.PickLeague("", true); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(e.configPath())
	old := time.Unix(1_500_000_000, 0)
	if err := os.Chtimes(e.configPath(), old, old); err != nil {
		t.Fatal(err)
	}
	if moved, err := e.adoptCurrentLeague(); moved || err != nil {
		t.Fatalf("moved=%v err=%v", moved, err)
	}
	after, err := os.Stat(e.configPath())
	if err != nil || !after.ModTime().Equal(old) {
		t.Errorf("the settings were saved again (%v, was %v): %v", after.ModTime(), before.ModTime(), err)
	}
}

// Whoever makes the commit that moves the league (here a profile being
// switched to, before any run), the other profiles move too and the move is
// announced once.
func TestLeagueMovedByAProfileSwitchIsAnnounced(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	var notes []string
	e := New(Options{Dir: dir, OutPath: filepath.Join(dir, "personal.filter"), GameDir: dir,
		Notify: func(title, _ string) { notes = append(notes, title) }})
	cfg, err := e.SwitchProfile("Campaign")
	if err != nil {
		t.Fatal(err)
	}
	if saved, _ := e.SetConfig(cfg); saved.LeagueName != "Conquerors of Wraeclast" {
		t.Fatalf("league = %q", saved.LeagueName)
	}
	for _, p := range e.loadProfiles().Profiles {
		if p.Config.LeagueName != "Conquerors of Wraeclast" {
			t.Errorf("profile %q stayed on %q", p.Name, p.Config.LeagueName)
		}
	}
	if err := e.run(offlineRun(t, e)); err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Errorf("the move should be announced once: %v", notes)
	}
}

// A profile store that does not read is not replaced by the saves the app
// makes by itself.
func TestLeagueMoveLeavesAnUnreadableProfileStore(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	broken := []byte(`{"version":1,"profiles":[{"name":"Mine","config":`)
	if err := os.WriteFile(filepath.Join(dir, "profiles.json"), broken, 0o644); err != nil {
		t.Fatal(err)
	}
	e := New(Options{Dir: dir})
	if moved, err := e.adoptCurrentLeague(); !moved || err != nil {
		t.Fatalf("moved=%v err=%v", moved, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "profiles.json")); string(got) != string(broken) {
		t.Errorf("the profile store was rewritten: %d bytes", len(got))
	}
}

// A league that left the list and came back is news again when it leaves a
// second time.
func TestLeagueGoneTwiceIsAnnouncedTwice(t *testing.T) {
	e := newTestEngine(t)
	var notes []string
	e.opt.Notify = func(title, _ string) { notes = append(notes, title) }
	serveLeagues(t, e, "Next League", "Event", "Standard")
	e.refreshLeagues(context.Background())
	if _, err := e.PickLeague("Event", false); err != nil {
		t.Fatal(err)
	}
	for i, list := range [][]string{{"Next League", "Standard"}, {"Next League", "Event", "Standard"}, {"Next League", "Standard"}} {
		serveLeagues(t, e, list...)
		e.refreshLeagues(context.Background())
		if want := []int{1, 1, 2}[i]; len(notes) != want {
			t.Fatalf("after list %d: %d notices, want %d", i, len(notes), want)
		}
	}
}

// A settings save or a filter edit built on settings read before a league
// pick keeps the league in force at the commit.
func TestSaveKeepsTheLeagueInForce(t *testing.T) {
	e := newTestEngine(t)
	serveLeagues(t, e, "Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore")
	e.refreshLeagues(context.Background())
	window := e.Config() // a window's copy, on Automatic
	window.MinValue = 77
	if _, err := e.PickLeague("HC Conquerors of Wraeclast", false); err != nil {
		t.Fatal(err)
	}
	saved, err := e.SetConfigKeepLeague(window)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LeagueName != "HC Conquerors of Wraeclast" || saved.LeagueAuto || saved.MinValue != 77 {
		t.Errorf("saved league %q auto=%v min=%v", saved.LeagueName, saved.LeagueAuto, saved.MinValue)
	}
}

// An automatic league whose switch could not be saved is switched by the
// next run, though the league list is fresh by then.
func TestAutomaticLeagueSwitchIsRetriedByTheRun(t *testing.T) {
	e := newTestEngine(t)
	serveLeagues(t, e, "Old League", "Standard")
	e.refreshLeagues(context.Background())
	// The new league arrives while the settings cannot be saved.
	if err := os.Remove(e.configPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(e.configPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	serveLeagues(t, e, "Next League", "HC Next League", "Standard")
	if e.refreshLeagues(context.Background()) || e.Config().LeagueName != "Old League" {
		t.Fatalf("league = %q", e.Config().LeagueName)
	}
	e.stMu.Lock()
	retry := !e.retryAt.IsZero()
	e.stMu.Unlock()
	if !retry {
		t.Error("no retry scheduled after the failed switch")
	}
	if err := os.Remove(e.configPath()); err != nil {
		t.Fatal(err)
	}
	if moved, err := e.adoptCurrentLeague(); !moved || err != nil || e.Config().LeagueName != "Next League" {
		t.Fatalf("moved=%v err=%v league=%q", moved, err, e.Config().LeagueName)
	}
}

// A hardcore league listed first, whatever way its name says so, is no
// league to move a softcore pick to.
func TestHardcoreLeagueListedFirstMovesNothing(t *testing.T) {
	e := newTestEngine(t)
	serveLeagues(t, e, "Foo HC", "Standard")
	e.refreshLeagues(context.Background())
	e.cfgMu.Lock()
	e.cfg.LeagueName, e.cfg.LeagueAuto, e.cfg.LeagueSeason = "Standard", false, ""
	e.cfgMu.Unlock()
	if moved, _ := e.adoptCurrentLeague(); moved || e.Config().LeagueName != "Standard" {
		t.Fatalf("a softcore pick moved to %q", e.Config().LeagueName)
	}
	// With the softcore league listed after it, that one is the current
	// league: for Automatic and for a pick left from before the season.
	serveLeagues(t, e, "Foo HC", "Foo", "Standard")
	if !e.refreshLeagues(context.Background()) || e.Config().LeagueName != "Foo" || !e.Config().LeagueAuto {
		t.Fatalf("league = %q auto=%v", e.Config().LeagueName, e.Config().LeagueAuto)
	}
}

// The profile store is created by a settings save only when there is none.
func TestSyncActiveProfileCreatesOnlyAMissingStore(t *testing.T) {
	e := newTestEngine(t)
	if _, err := os.Stat(e.profilesPath()); err == nil {
		if err := os.Remove(e.profilesPath()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.SetConfig(e.Config()); err != nil {
		t.Fatal(err)
	}
	if st, ok := e.readProfiles(); !ok || len(st.Profiles) != 1 {
		t.Fatalf("no store created for a fresh install: %+v", st)
	}
	broken := []byte("{")
	if err := os.WriteFile(e.profilesPath(), broken, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SetConfig(e.Config()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(e.profilesPath()); string(got) != string(broken) {
		t.Error("an unreadable store was replaced")
	}
}

// A profile store that cannot be written must not keep the prices of the
// league in force from being fetched: the run does its work, then fails, to
// be tried again for the profiles.
func TestProfileStoreThatCannotBeWrittenDoesNotBlockPrices(t *testing.T) {
	dir := t.TempDir()
	seedOldLeague(t, dir, time.Now())
	e := New(Options{Dir: dir})
	if err := os.Chmod(e.profilesPath(), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(e.profilesPath(), 0o644) })
	err := e.run(offlineRun(t, e))
	if e.Config().LeagueName != "Conquerors of Wraeclast" {
		t.Fatalf("league in force = %q", e.Config().LeagueName)
	}
	if stale := e.loadProfiles().Profiles[0].Config.LeagueName; stale != "Standard" {
		t.Skipf("the read-only file was replaced on this system (profile on %q)", stale)
	}
	if err == nil {
		t.Error("the run reported success with profiles left on the old league")
	}
	e.snapMu.Lock()
	priced := e.snap != nil
	e.snapMu.Unlock()
	if !priced {
		t.Error("the run stopped before the prices")
	}
	if err := os.Chmod(e.profilesPath(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.run(offlineRun(t, e)); err != nil {
		t.Fatal(err)
	}
	for _, p := range e.loadProfiles().Profiles {
		if p.Config.LeagueName != "Conquerors of Wraeclast" {
			t.Errorf("profile %q still on %q after the retry", p.Name, p.Config.LeagueName)
		}
	}
}

func TestSeasonLeague(t *testing.T) {
	list := []string{"Conquerors of Wraeclast", "HC SSF Conquerors of Wraeclast", "HC Conquerors of Wraeclast", "Standard", "Hardcore"}
	for _, tc := range []struct {
		picked, want string
		auto         bool
	}{
		{"Standard", "Conquerors of Wraeclast", true},
		{"Forbidden Rites", "Conquerors of Wraeclast", true},
		{"Hardcore", "HC Conquerors of Wraeclast", false},
		{"HC Forbidden Rites", "HC Conquerors of Wraeclast", false},
		{"SSF Standard", "", false},
		{"Solo Self-Found Forbidden Rites", "", false},
		{"HC Ruthless Forbidden Rites", "", false},
		{"Ruthless", "", false},
		{"SSF", "", false},
		{"HC SSF", "", false},
		{"Forbidden Rites SSF", "", false},
	} {
		if got, auto := seasonLeague(tc.picked, "Conquerors of Wraeclast", list); got != tc.want || auto != tc.auto {
			t.Errorf("%s: %q auto=%v, want %q auto=%v", tc.picked, got, auto, tc.want, tc.auto)
		}
	}
	if got, _ := seasonLeague("Hardcore", "Conquerors of Wraeclast", []string{"Conquerors of Wraeclast", "HC SSF Conquerors of Wraeclast"}); got != "" {
		t.Errorf("a hardcore pick went to %q with no hardcore trade league listed", got)
	}
	for league, other := range map[string]bool{
		"Standard": true, "Hardcore": true, "Forbidden Rites": true, "Conquerors of Wraeclast Gauntlet": true,
		"Conquerors of Wraeclast": false, "HC Conquerors of Wraeclast": false, "SSF Conquerors of Wraeclast": false, "": false,
	} {
		if got := otherSeason(league, "Conquerors of Wraeclast"); got != other {
			t.Errorf("otherSeason(%q) = %v", league, got)
		}
	}
	if otherSeason("Hardcore", "Standard") || otherSeason("Standard", "") {
		t.Error("between seasons, or with no list, no league is another season's")
	}
}
