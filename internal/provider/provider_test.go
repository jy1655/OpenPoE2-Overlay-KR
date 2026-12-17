package provider

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"poe2filter/internal/prices"
)

var now = time.Date(2026, 10, 17, 20, 0, 0, 0, time.UTC)

func saveSnap(t *testing.T, path, league string, age time.Duration) {
	t.Helper()
	s := &prices.Snapshot{SchemaVersion: prices.SchemaVersion, League: league, GeneratedAt: now.Add(-age),
		Rates: prices.Rates{DivineEx: 700}, Currency: []prices.CurrencyPrice{{Name: "Exalted Orb", ValueEx: 1}}}
	if err := prices.Save(path, s); err != nil {
		t.Fatal(err)
	}
}

func TestCacheAgeAndLeague(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prices.json")
	saveSnap(t, path, "Rites", 5*time.Hour)
	at := func() time.Time { return now }
	if _, err := (Cache{Path: path, MaxAge: 6 * time.Hour, League: "Rites", Now: at}).Get(context.Background()); err != nil {
		t.Fatalf("recent cache refused: %v", err)
	}
	if _, err := (Cache{Path: path, MaxAge: 4 * time.Hour, League: "Rites", Now: at}).Get(context.Background()); err == nil {
		t.Fatal("old cache served")
	}
	if _, err := (Cache{Path: path, MaxAge: 6 * time.Hour, League: "Standard", Now: at}).Get(context.Background()); err == nil {
		t.Fatal("other league served")
	}
	// Without limits it serves whatever is on disk.
	if _, err := (Cache{Path: path}).Get(context.Background()); err != nil {
		t.Fatalf("plain cache: %v", err)
	}
}

type fake struct {
	name string
	err  error
}

func (f fake) Name() string { return f.name }
func (f fake) Get(context.Context) (*prices.Snapshot, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &prices.Snapshot{}, nil
}

// Shared prices failed: the last prices serve while recent, then the app
// collects its own, and when that fails too the last prices of any age.
func TestChainFallsBackByAge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prices.json")
	at := func() time.Time { return now }
	chain := func(local error) Chain {
		return Chain{
			fake{"shared", errors.New("download failed")},
			Cache{Path: path, MaxAge: 6 * time.Hour, League: "Rites", Now: at},
			fake{"local", local},
			Cache{Path: path},
		}
	}
	saveSnap(t, path, "Rites", 2*time.Hour)
	if _, src, _ := chain(nil).Get(context.Background()); src != "önbellek" {
		t.Errorf("recent: %s", src)
	}
	saveSnap(t, path, "Rites", 7*time.Hour)
	if _, src, _ := chain(nil).Get(context.Background()); src != "local" {
		t.Errorf("old: %s", src)
	}
	if _, src, err := chain(errors.New("offline")).Get(context.Background()); err != nil || src != "önbellek" {
		t.Errorf("old, offline: %s %v", src, err)
	}
}

// ofLeague is a provider that always has that league's prices.
type ofLeague string

func (l ofLeague) Name() string { return "local" }
func (l ofLeague) Get(context.Context) (*prices.Snapshot, error) {
	return &prices.Snapshot{League: string(l)}, nil
}

// A league that has only just opened has prices nowhere. The chain then
// passes over the prices of another league that are at hand (a league that
// has ended) and collects the stand-in league's, keeps those while they are
// recent, and falls back on whatever is at hand only when that fails too.
func TestStandInLeagueComesBeforeAnotherLeaguesCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prices.json")
	at := func() time.Time { return now }
	failing := fake{name: "local", err: errors.New("no source provided the divine rate")}
	chain := func(standIn Provider) Chain {
		return Chain{
			failing,
			Cache{Path: path, League: "New League", Now: at},
			Cache{Path: path, League: "Standard", MaxAge: 6 * time.Hour, Now: at},
			Named{As: "stand-in league", Provider: standIn},
			Cache{Path: path, Now: at},
		}
	}
	// A new install: nothing at hand.
	snap, source, err := chain(ofLeague("Standard")).Get(context.Background())
	if err != nil || source != "stand-in league" || snap.League != "Standard" {
		t.Fatalf("new install: %v, source %q, snapshot %+v", err, source, snap)
	}
	// The ended league's prices at hand: the stand-in still serves.
	saveSnap(t, path, "Forbidden Rites", 72*time.Hour)
	snap, source, err = chain(ofLeague("Standard")).Get(context.Background())
	if err != nil || source != "stand-in league" || snap.League != "Standard" {
		t.Fatalf("ended league at hand: %v, source %q, snapshot %+v", err, source, snap)
	}
	// Recent stand-in prices at hand are used as they are, older ones collected again.
	down := fake{name: "local", err: errors.New("offline")}
	saveSnap(t, path, "Standard", time.Hour)
	if _, source, err = chain(down).Get(context.Background()); err != nil || source != (Cache{}).Name() {
		t.Fatalf("recent stand-in prices: %v, source %q", err, source)
	}
	saveSnap(t, path, "Standard", 7*time.Hour)
	if _, source, err = chain(ofLeague("Standard")).Get(context.Background()); err != nil || source != "stand-in league" {
		t.Fatalf("old stand-in prices: %v, source %q", err, source)
	}
	// The league's own old prices come before any stand-in.
	saveSnap(t, path, "New League", 72*time.Hour)
	if snap, source, err = chain(ofLeague("Standard")).Get(context.Background()); err != nil || source != (Cache{}).Name() || snap.League != "New League" {
		t.Fatalf("own old prices: %v, source %q, snapshot %+v", err, source, snap)
	}
	// Nothing reachable at all: whatever is at hand.
	saveSnap(t, path, "Forbidden Rites", 72*time.Hour)
	if snap, source, err = chain(down).Get(context.Background()); err != nil || source != (Cache{}).Name() || snap.League != "Forbidden Rites" {
		t.Fatalf("offline: %v, source %q, snapshot %+v", err, source, snap)
	}
}

type sharedStore struct{ snap *prices.Snapshot }

func (s sharedStore) Prices(string, time.Duration) (*prices.Snapshot, error) { return s.snap, nil }

// The scan servers may still publish a name a patch took away: the prices
// kept on disk carry the current one.
func TestSharedPricesAreSavedUnderTheCurrentNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prices.json")
	snap := &prices.Snapshot{SchemaVersion: prices.SchemaVersion, League: "Rites", GeneratedAt: now,
		Rates: prices.Rates{DivineEx: 700}, Currency: []prices.CurrencyPrice{{Name: "Crimson Silver", APIID: "crimson-silver", ValueEx: 15}}}
	rename := func(name string) string {
		if name == "Crimson Silver" {
			return "Sanguar Oil"
		}
		return name
	}
	p := SharedPrices{Store: sharedStore{snap}, League: "Rites", MaxAge: time.Hour, CachePath: path, Rename: rename}
	if _, err := p.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	saved, err := prices.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c := saved.Currency; len(c) != 1 || c[0].Name != "Sanguar Oil" || c[0].APIID != "crimson-silver" {
		t.Errorf("saved %+v", c)
	}
}
