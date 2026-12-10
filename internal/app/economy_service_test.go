package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEconomyDiskFreshness(t *testing.T) {
	meta := Meta{DataDir: t.TempDir()}
	svc := newEconomyService(meta.DataDir, nil)
	calls := 0
	fetch := func(time.Time) (string, error) { calls++; return "rate", nil }
	entry, err := cachedEconomy(svc, "Standard", "catalog", fetch)
	if err != nil || entry.Data != "rate" {
		t.Fatal(entry, err)
	}
	// A second app reads the on-disk record without making a network request.
	restarted := newEconomyService(meta.DataDir, nil)
	again, err := cachedEconomy(restarted, "Standard", "catalog", fetch)
	if err != nil || calls != 1 || !entry.Updated.Equal(again.Updated) {
		t.Fatal(again, err, calls)
	}
}

func TestEconomyFailureCooldown(t *testing.T) {
	svc := newEconomyService(t.TempDir(), nil)
	fetch := func(time.Time) (string, error) { return "", errors.New("offline") }
	entry, err := cachedEconomy(svc, "Hardcore", "catalog", fetch)
	if err == nil || !entry.Updated.IsZero() {
		t.Fatal(entry, err)
	}
	never := func(time.Time) (string, error) { t.Fatal("unexpected refresh"); return "", nil }
	if _, err := cachedEconomy(svc, "Hardcore", "catalog", never); err == nil {
		t.Fatal("cached failure appeared successful")
	}
}

func TestEconomyExpiredCacheFallsBack(t *testing.T) {
	svc := newEconomyService(t.TempDir(), nil)
	entry, err := cachedEconomy(svc, "Standard", "catalog", func(time.Time) (string, error) { return "saved", nil })
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(svc.dataDir, "economy-v1", "*", "catalog.json"))
	if err != nil || len(paths) != 1 {
		t.Fatal(paths, err)
	}
	entry.Attempt = time.Now().Add(-time.Hour)
	entry.Updated = entry.Attempt
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(paths[0], raw, 0600); err != nil {
		t.Fatal(err)
	}
	restarted := newEconomyService(svc.dataDir, nil)
	got, err := cachedEconomy(restarted, "Standard", "catalog", func(time.Time) (string, error) { return "", errors.New("offline") })
	if err != nil || got.Data != "saved" || !got.Updated.Equal(entry.Updated) || !got.Attempt.After(entry.Attempt) {
		t.Fatal(got, err)
	}
}
