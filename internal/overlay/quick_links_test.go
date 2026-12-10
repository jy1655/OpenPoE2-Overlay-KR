package overlay

import (
	"os"
	"path/filepath"
	"poe2filter/internal/i18n"
	"slices"
	"testing"
)

func TestCustomLinkValidation(t *testing.T) {
	for _, address := range []string{"http://example.com", "javascript:alert(1)", "//example.com", "https:example.com", "https://", "https://example.com\\@other.test", "https://user:pw@example.com", "https://example.com/\nabc"} {
		if ValidLinkURL(address) {
			t.Errorf("accepted %q", address)
		}
	}
	link := QuickLink{ID: "custom-a", Label: "한글", URL: "https://example.com/경로?q=1#section"}
	if !ValidCustomLinks([]QuickLink{link}) {
		t.Fatal("valid link rejected")
	}
	if ValidCustomLinks([]QuickLink{link, link}) {
		t.Fatal("duplicate id")
	}
	link.Label = " "
	if ValidCustomLinks([]QuickLink{link}) {
		t.Fatal("empty label")
	}
}
func TestChatDefaultsByInterfaceLanguage(t *testing.T) {
	defer i18n.Set(i18n.Current())
	path := filepath.Join(t.TempDir(), "overlay.json")
	i18n.Set(i18n.EN)
	en := LoadSettings(path).Commands
	i18n.Set(i18n.KO)
	ko := LoadSettings(path).Commands
	if len(en) != 4 || en[3].Text != "@{last} Sold, sorry." || len(ko) != 6 || !slices.Equal(en[:3], ko[:3]) || ko[3].Text != "@{last} 죄송합니다, 이미 판매되었습니다." || ko[4].Text != "@{last} 잠시만 기다려 주세요." || ko[5].Text != "@{last} 감사합니다!" {
		t.Fatal(en, ko)
	}
	for _, saved := range [][]ChatCommand{en, {}, {{Hotkey: "F4", Text: "/kick {last}"}}} {
		cfg := DefaultSettings()
		cfg.Commands = saved
		if err := SaveSettings(path, cfg); err != nil {
			t.Fatal(err)
		}
		if got := LoadSettings(path).Commands; !slices.Equal(got, saved) {
			t.Fatalf("saved %v, loaded %v", saved, got)
		}
	}
}
func TestQuickLinkHotkeyUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, []byte(`{"hotkey":"Alt+D","chat_commands":[{"hotkey":"Alt+L","text":"/hideout"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := LoadSettings(path)
	if cfg.DBHotkey != "" || cfg.LinksHotkey != "" || cfg.DistinctHotkeys() != nil {
		t.Fatal(cfg)
	}
}
