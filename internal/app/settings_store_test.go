package app

import (
	"path/filepath"
	"sync"
	"testing"

	"poe2filter/internal/overlay"
)

func testSettings(t *testing.T) *settingsStore {
	t.Helper()
	return &settingsStore{path: filepath.Join(t.TempDir(), "overlay.json"), value: overlay.DefaultSettings()}
}

func TestSettingsPartialUpdates(t *testing.T) {
	s := testSettings(t)
	_, err := s.Update(func(v *overlay.Settings) {
		v.CampaignBox = true
		v.TradeWhispers.TabSides = map[string]int{"Quad": 24}
		v.LootCorner = overlay.EarningsCustom
		v.LootX = .4
	})
	if err != nil {
		t.Fatal(err)
	}
	var called int
	s.Subscribe(func(old, next overlay.Settings) {
		called++
		if old.StashAccount == next.StashAccount || next.StashAccount != "player" || !next.CampaignBox || next.LootX != .4 || next.TradeWhispers.TabSides["Quad"] != 24 {
			t.Fatalf("unexpected settings change")
		}
		// Neither subscriber arguments nor values returned by Get share mutable fields.
		delete(old.TradeWhispers.TabSides, "Quad")
		delete(next.TradeWhispers.TabSides, "Quad")
	})
	got, err := s.patch(map[string]any{"stash_account": "player", "trade_whispers": map[string]any{"enabled": true}})
	if err != nil || !got.TradeWhispers.Enabled || called != 1 {
		t.Fatalf("patch: %v calls=%d", err, called)
	}
	delete(got.TradeWhispers.TabSides, "Quad")
	delete(s.Get().TradeWhispers.TabSides, "Quad")
	if s.Get().TradeWhispers.TabSides["Quad"] != 24 || overlay.LoadSettings(s.path).TradeWhispers.TabSides["Quad"] != 24 {
		t.Fatal("nested preferences lost")
	}
}

func TestSettingsConcurrentUpdates(t *testing.T) {
	s := testSettings(t)
	const updates = 32
	var wg sync.WaitGroup
	var changes int
	s.Subscribe(func(old, next overlay.Settings) {
		if next.StashThreshold != old.StashThreshold+1 {
			t.Error("lost increment")
		}
		changes++
	})
	initial := s.Get().StashThreshold
	for range updates {
		wg.Go(func() {
			if _, err := s.Update(func(v *overlay.Settings) { v.StashThreshold++ }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if changes != updates || s.Get().StashThreshold != initial+updates || overlay.LoadSettings(s.path).StashThreshold != initial+updates {
		t.Fatalf("changes=%d threshold=%v", changes, s.Get().StashThreshold)
	}
}

func TestSettingsDeliveryOrder(t *testing.T) {
	s := testSettings(t)
	var seen []string
	s.Subscribe(func(_, v overlay.Settings) {
		if v.StashAccount == "first" {
			_, err := s.Update(func(v *overlay.Settings) { v.StashAccount = "second" })
			if err != nil {
				t.Fatal(err)
			}
		}
	})
	s.Subscribe(func(_, v overlay.Settings) { seen = append(seen, v.StashAccount) })
	_, err := s.Update(func(v *overlay.Settings) { v.StashAccount = "first" })
	if err != nil || len(seen) != 2 || seen[0] != "first" || seen[1] != "second" {
		t.Fatal(seen, err)
	}
}

func TestFailedSettingsSaveRestoresBindings(t *testing.T) {
	s := testSettings(t)
	s.path = t.TempDir() // an existing directory cannot be replaced with overlay.json
	old := s.Get()
	var bound string
	s.rebind = func(_, next overlay.Settings) error { bound = next.Hotkey; return nil }
	s.Subscribe(func(overlay.Settings, overlay.Settings) { t.Fatal("failed save notified") })
	_, err := s.Update(func(v *overlay.Settings) { v.Hotkey = "Ctrl+Alt+K" })
	if err == nil || s.Get().Hotkey != old.Hotkey || bound != old.Hotkey {
		t.Fatal("failed save changed settings or registrations", err)
	}
}

// What a price check starts with is edited one kind at a time, the app's own
// choice is not stored, and a copy handed out cannot change the stored one.
func TestPriceStartEdits(t *testing.T) {
	s := testSettings(t)
	patch := func(kind, start string) {
		t.Helper()
		if _, err := s.patch(map[string]any{"price_start": map[string]any{kind: start}}); err != nil {
			t.Fatal(err)
		}
	}
	patch("affixed", "exact")
	patch("base", "quick")
	s.Get().PriceStart["affixed"] = "quick-broad"
	if got := s.Get().PriceStart; len(got) != 2 || got["affixed"] != "exact" || got["base"] != "quick" {
		t.Fatalf("got %v", got)
	}
	patch("affixed", "quick")
	if got := overlay.LoadSettings(s.path).PriceStart; len(got) != 1 || got["base"] != "quick" {
		t.Fatalf("stored %v", got)
	}
}
