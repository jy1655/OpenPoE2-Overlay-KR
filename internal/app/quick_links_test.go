package app

import (
	"path/filepath"
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func TestItemDBURL(t *testing.T) {
	for _, tc := range []struct {
		item overlay.Item
		slug string
	}{
		{overlay.Item{Rarity: "unique", Name: "Ahn's Citadel", BaseType: "Shield", DisplayName: "번역된 이름"}, "Ahn%27s_Citadel"},
		{overlay.Item{Rarity: "rare", Name: "Doom Band", BaseType: "Gold Ring"}, "Gold_Ring"},
		{overlay.Item{Rarity: "gem", BaseType: "Spark"}, "Spark"},
		{overlay.Item{Rarity: "unique", Unidentified: true, BaseType: "Gold Ring"}, "Gold_Ring"},
		{overlay.Item{BaseType: "100% #1?"}, "100%25_%231%3F"},
	} {
		got := itemDBURL(tc.item)
		if got != "https://poe2db.tw/kr/"+tc.slug || !allowedDBURL(got) {
			t.Errorf("%+v: %s", tc.item, got)
		}
	}
}

func TestDBAllowlist(t *testing.T) {
	for _, raw := range []string{"https://poe2db.tw/kr/", "https://poe2db.tw/us/Spark"} {
		if !allowedDBURL(raw) {
			t.Errorf("rejected %q", raw)
		}
	}
	for _, raw := range []string{"", "http://poe2db.tw/kr/A", "https://poe2db.tw.evil.test/kr/A", "https://poe2db.tw:444/kr/A", "https://evil@poe2db.tw/kr/A", "https://poe2db.tw/jp/A", "https://poe2db.tw/kr/%2e%2e", "https://poe2db.tw/kr/%2f..", "https://poe2db.tw/kr/%5c..", "https://poe2db.tw/kr/A?x=1", "https://poe2db.tw/kr/A#foo"} {
		if allowedDBURL(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestQuickLinkSettingsAndResolution(t *testing.T) {
	settings := &settingsStore{path: filepath.Join(t.TempDir(), "overlay.json"), value: overlay.DefaultSettings()}
	client := trade.NewInteractiveClient(edition.International(), "Standard", 1)
	s := &QuickLinkService{settings: settings, edition: func() edition.Edition { return client.Edition() }}
	links := []overlay.QuickLink{{ID: "custom-two", Label: "둘", URL: "https://example.com/b"}, {ID: "custom-one", Label: "하나", URL: "https://example.com/a"}}
	if err := s.SaveCustomLinks(links); err != nil {
		t.Fatal(err)
	}
	settings.value = overlay.LoadSettings(settings.path)
	for _, ed := range []edition.Edition{edition.International(), edition.Kakao()} {
		client = trade.NewInteractiveClient(ed, "Standard", 1)
		got := s.QuickLinks()
		if got[0].URL != "https://"+client.Host()+"/trade2" || got[len(got)-2] != links[0] || got[len(got)-1] != links[1] {
			t.Fatal(got)
		}
	}
	if err := s.OpenQuickLink("https://example.com"); err == nil {
		t.Fatal("accepted URL as ID")
	}
	if err := s.SaveCustomLinks([]overlay.QuickLink{{ID: "patch", Label: "override", URL: "https://example.com"}}); err == nil {
		t.Fatal("replaced built-in")
	}
	if err := s.SaveCustomLinks(nil); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenQuickLink("custom-one"); err == nil {
		t.Fatal("removed ID still resolves")
	}
}
