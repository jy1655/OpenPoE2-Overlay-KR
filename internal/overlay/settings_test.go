package overlay

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOverlayIsOffUntilEnabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	if s := LoadSettings(path); s.Enabled {
		t.Fatal("a fresh install must start with the overlay off")
	}
	// A partial file (e.g. only a custom hotkey) must not switch it on either.
	if err := os.WriteFile(path, []byte(`{"hotkey":"Alt+D"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.Enabled || s.Hotkey != "Alt+D" {
		t.Fatalf("got %+v", s)
	}
	// Someone who switched it on keeps it on.
	if err := SaveSettings(path, Settings{Enabled: true, Hotkey: "Alt+E", UIScale: 100}); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); !s.Enabled {
		t.Fatal("saved opt-in was lost")
	}
}

func TestAISettingsUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	for _, tc := range []struct{ saved, key, delivery string }{
		{`{}`, "Alt+V", "clipboard"},
		{`{"market_hotkey":"Alt+V"}`, "", "clipboard"},
		{`{"ai_hotkey":"","ai_delivery":"codex"}`, "", "codex"},
		{`{"ai_hotkey":"Ctrl+Q","ai_delivery":"unknown"}`, "Ctrl+Q", "clipboard"},
	} {
		if err := os.WriteFile(path, []byte(tc.saved), 0600); err != nil {
			t.Fatal(err)
		}
		s := LoadSettings(path)
		if s.AIHotkey != tc.key || s.AIDelivery != tc.delivery {
			t.Errorf("%s: got %q %q", tc.saved, s.AIHotkey, s.AIDelivery)
		}
	}
}

func TestChatCommandShortcuts(t *testing.T) {
	var old Settings // an overlay.json from before the chat commands
	old.Normalize()
	if got := old.ChatCommands(); len(got) != 4 || got[0] != (ChatCommand{"F5", "/hideout"}) ||
		got[2] != (ChatCommand{"F7", "/invite {last}"}) || got[3].Hotkey != "F8" {
		t.Fatalf("defaults: %v", got)
	}
	// The first build had two fixed shortcuts; a changed one is kept.
	first := Settings{HideoutHotkey: "F9", DndHotkey: "F6"}
	first.Normalize()
	if first.Commands[0] != (ChatCommand{"F9", "/hideout"}) || first.HideoutHotkey != "" {
		t.Fatalf("migration: %+v", first)
	}
	// A list the player emptied stays empty; a half-filled row is not bound.
	emptied := Settings{Commands: []ChatCommand{}}
	emptied.Normalize()
	if len(emptied.Commands) != 0 {
		t.Fatalf("emptied list refilled: %v", emptied.Commands)
	}
	half := Settings{Commands: []ChatCommand{{Hotkey: "F7"}, {Hotkey: "F8", Text: "  @{last}\n sold  "}}}
	half.Normalize()
	if got := half.ChatCommands(); len(got) != 1 || got[0].Text != "@{last} sold" {
		t.Fatalf("ready commands: %v", got)
	}
	if old.PanelHotkey != "F9" {
		t.Fatalf("panel shortcut: %q", old.PanelHotkey)
	}
	s := DefaultSettings()
	if err := s.DistinctHotkeys(); err != nil {
		t.Fatal(err)
	}
	clash := s
	clash.Commands = append([]ChatCommand(nil), s.Commands...)
	clash.Commands[3].Hotkey = "F9" // the panel's key
	if clash.DistinctHotkeys() == nil {
		t.Fatal("a command on the panel's key was accepted")
	}
	s.Commands[1].Hotkey = "alt+e" // same as the price check, in another case
	if s.DistinctHotkeys() == nil {
		t.Fatal("a shortcut used twice was accepted")
	}
}

func TestExpeditionHotkeyDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	// A file from before the shortcut existed gets Alt+Q…
	if err := os.WriteFile(path, []byte(`{"enabled":true,"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.ExpeditionHotkey != "Alt+Q" {
		t.Fatalf("got %q", s.ExpeditionHotkey)
	}
	// …unless Alt+Q already does something else.
	if err := os.WriteFile(path, []byte(`{"enabled":true,"chat_commands":[{"hotkey":"Alt+Q","text":"/hideout"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.ExpeditionHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("got %q, %v", s.ExpeditionHotkey, s.DistinctHotkeys())
	}
	// A cleared shortcut stays cleared.
	if err := os.WriteFile(path, []byte(`{"enabled":true,"expedition_hotkey":""}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.ExpeditionHotkey != "" {
		t.Fatalf("got %q", s.ExpeditionHotkey)
	}
}

func TestScreenshotHotkeyMigration(t *testing.T) {
	for _, tc := range []struct{ stored, want string }{
		{`{"enabled":true}`, "Alt+F11"},
		{`{"enabled":true,"market_hotkey":"Alt+F11"}`, ""},
		{`{"enabled":true,"screenshot_hotkey":""}`, ""},
	} {
		path := filepath.Join(t.TempDir(), "overlay.json")
		if err := os.WriteFile(path, []byte(tc.stored), 0600); err != nil {
			t.Fatal(err)
		}
		if got := LoadSettings(path).ScreenshotHotkey; got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.stored, got, tc.want)
		}
	}
}

// The tracker shortcut comes as Alt+K, unless the player already gave Alt+K
// to something else.
func TestTrackerHotkeyDefault(t *testing.T) {
	s := DefaultSettings()
	s.Normalize()
	if s.TrackerHotkey != "Alt+K" {
		t.Fatalf("default %q", s.TrackerHotkey)
	}
	s.Commands = append(s.Commands, ChatCommand{Hotkey: "Alt+K", Text: "/hideout"})
	s.Normalize()
	if s.TrackerHotkey != "" {
		t.Fatalf("taken Alt+K kept: %q", s.TrackerHotkey)
	}
	s = DefaultSettings()
	s.TrackerHotkey = s.Hotkey
	if s.DistinctHotkeys() == nil {
		t.Fatal("tracker shortcut equal to the price check was accepted")
	}
}

// The inventory scan comes off, with Alt+I ready for when it is turned on;
// a player who already gave Alt+I to something else keeps it, and an
// unknown mode reads as off.
func TestStashShortcutMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	if fresh := LoadSettings(path); fresh.StashHotkey != "Alt+T" || fresh.DistinctHotkeys() != nil {
		t.Fatal(fresh)
	}
	for _, tc := range []struct{ raw, want string }{
		{`{"speedrun_hotkey":"Alt+T"}`, ""},
		{`{"speedrun_hotkey":"Alt+Y"}`, "Alt+T"},
		{`{"speedrun_hotkey":"","stash_hotkey":""}`, ""},
	} {
		if err := os.WriteFile(path, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		s := LoadSettings(path)
		if s.StashHotkey != tc.want || s.DistinctHotkeys() != nil {
			t.Fatal(tc, s)
		}
	}
}

// The automatic scan modes read the screen without a key press, which GGG's
// third-party policy forbids; a file that chose one keeps scanning, on the
// shortcut only.
func TestInventoryScanAutoModesBecomeManual(t *testing.T) {
	for _, mode := range []string{"auto", "area"} {
		path := filepath.Join(t.TempDir(), "overlay.json")
		if err := os.WriteFile(path, []byte(`{"enabled":true,"inventory_scan":"`+mode+`","stash_auto":true,"campaign_over_panels":false}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if s := LoadSettings(path); s.InventoryScan != ScanManual {
			t.Fatalf("%s: %q", mode, s.InventoryScan)
		}
	}
}

func TestInventoryScanDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(path, []byte(`{"enabled":true,"hotkey":"Alt+E"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.InventoryScan != ScanOff || s.InventoryScanHotkey != "Alt+I" {
		t.Fatalf("old file: %q %q", s.InventoryScan, s.InventoryScanHotkey)
	}
	if s := LoadSettings(path); s.LootBoxHidden || s.LootCorner != EarningsCustom || s.LootX != defaultLootX || s.LootY != defaultLootY {
		t.Fatalf("old file's loot box: %v %q %v %v", s.LootBoxHidden, s.LootCorner, s.LootX, s.LootY)
	}
	if s := LoadSettings(path); s.CampaignBox || s.CampaignCorner != EarningsCustom || s.CampaignX != defaultCampaignX || s.CampaignY != defaultCampaignY {
		t.Fatalf("old file's campaign box: %v %q %v %v", s.CampaignBox, s.CampaignCorner, s.CampaignX, s.CampaignY)
	}
	if s := LoadSettings(path); !slices.Equal(s.LootBoxFields, DefaultLootBoxFields) {
		t.Fatalf("old file's box lines: %v", s.LootBoxFields)
	}
	if err := os.WriteFile(path, []byte(`{"loot_box_fields":["perMap","nonsense","status"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); !slices.Equal(s.LootBoxFields, []string{"status", "perMap"}) {
		t.Fatalf("picked box lines: %v", s.LootBoxFields)
	}
	if err := os.WriteFile(path, []byte(`{"loot_box_fields":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.LootBoxFields == nil || len(s.LootBoxFields) != 0 {
		t.Fatalf("no box lines picked: %v", s.LootBoxFields)
	}
	if err := os.WriteFile(path, []byte(`{"enabled":true,"inventory_scan":"sometimes","chat_commands":[{"hotkey":"Alt+I","text":"/hideout"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := LoadSettings(path); s.InventoryScan != ScanOff || s.InventoryScanHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("taken Alt+I: %q %q %v", s.InventoryScan, s.InventoryScanHotkey, s.DistinctHotkeys())
	}
	s := DefaultSettings()
	s.InventoryScan, s.InventoryScanHotkey = ScanManual, s.MarketHotkey
	if s.DistinctHotkeys() == nil {
		t.Fatal("scan shortcut equal to the market's was accepted")
	}
}

func TestPricePreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"market_hotkey":"Alt+G","ui_scale":175}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(path)
	if s.MainScale != 100 || s.UIScale != 175 || s.CloseMode != CloseOnClick || s.GuideHotkey != "" || s.SellerHotkey != "Ctrl+End" {
		t.Fatalf("legacy settings: %+v", s)
	}
	for _, tc := range []struct {
		mode, want                           string
		main, overlay, wantMain, wantOverlay int
	}{
		{"invalid", CloseOnClick, 201, 49, 200, 50}, {CloseOnMovement, CloseOnMovement, 1, 176, 50, 175}, {CloseManually, CloseManually, 0, 100, 100, 100},
	} {
		s.CloseMode, s.MainScale, s.UIScale = tc.mode, tc.main, tc.overlay
		s.Normalize()
		if s.CloseMode != tc.want || s.MainScale != tc.wantMain || s.UIScale != tc.wantOverlay {
			t.Errorf("%+v: got %s, %d, %d", tc, s.CloseMode, s.MainScale, s.UIScale)
		}
	}
}

func TestCampaignOpacityDefaultsAndStaysInRange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overlay.json")
	// A settings file from before the setting: the box keeps its look.
	if err := os.WriteFile(path, []byte(`{"enabled":true,"campaign_box":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path).CampaignOpacity; got != DefaultCampaignOpacity {
		t.Fatalf("missing value: %d", got)
	}
	for in, want := range map[int]int{35: 35, 100: 100, 3: MinCampaignOpacity, 250: 100, -5: MinCampaignOpacity} {
		if got := ClampCampaignOpacity(in); got != want {
			t.Errorf("clamp %d = %d, want %d", in, got, want)
		}
	}
	if err := os.WriteFile(path, []byte(`{"enabled":true,"campaign_opacity":400}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path).CampaignOpacity; got != 100 {
		t.Fatalf("out of range value: %d", got)
	}
}
