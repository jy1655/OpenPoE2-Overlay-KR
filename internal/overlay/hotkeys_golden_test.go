package overlay

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsGoldens(t *testing.T) {
	check := func(name string, value any) {
		t.Helper()
		got, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("testdata", name+".golden.json")
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.TrimSpace(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))), got) {
			t.Errorf("%s mismatch:\n%s", name, got)
		}
	}
	check("defaults", DefaultSettings())
	cases := map[string]string{
		"empty":          "{}",
		"malformed":      "{",
		"legacyCommands": `{"commands":null,"hideout_hotkey":" Alt+V ","dnd_hotkey":"Alt+R"}`,
		"taken":          `{"hotkey":"Alt+D","guide_hotkey":"Alt+H","hide_hotkey":"","market_hotkey":"Alt+Shift+Q","expedition_hotkey":"Alt+K","expedition_reset_hotkey":"Alt+I"}`,
		"unbound":        `{"ai_hotkey":"","ritual_hotkey":"","stash_hotkey":"","speedrun_hotkey":"","sheet_hotkey":null,"db_hotkey":" Alt+B ","links_hotkey":" Alt+P ","quick_filter_hotkey":" Alt+J "}`,
		"stashFree":      `{"speedrun_hotkey":"Alt+Y"}`,
		"duplicate":      `{"hotkey":"F1","market_hotkey":" f1 "}`,
	}
	results := map[string]map[string]any{}
	for name, input := range cases {
		path := filepath.Join(t.TempDir(), "overlay.json")
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(LoadSettings(path))
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		for k := range fields {
			if !strings.Contains(k, "hotkey") && k != "commands" {
				delete(fields, k)
			}
		}
		results[name] = fields
	}
	check("migrated-hotkeys", results)
}
