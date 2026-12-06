package app

import (
	"os"
	"path/filepath"
	"testing"

	"poe2filter/internal/overlay"
)

func TestFreeProfileName(t *testing.T) {
	cases := []struct {
		base  string
		taken []string
		want  string
	}{
		{"Campaign", nil, "Campaign"},
		{"Campaign", []string{"Default"}, "Campaign"},
		{"Campaign", []string{"campaign"}, "Campaign 2"},
		{"Mapping Strict", []string{"Mapping Strict", " mapping strict 2 "}, "Mapping Strict 3"},
		{"Campaign", []string{"Campaign", "Campaign 3"}, "Campaign 2"},
	}
	for _, c := range cases {
		if got := freeProfileName(c.base, c.taken); got != c.want {
			t.Errorf("freeProfileName(%q, %v) = %q, want %q", c.base, c.taken, got, c.want)
		}
	}
}

func TestLoadOverlaySettingsStartNotice(t *testing.T) {
	write := func(t *testing.T, path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("new install shows the card and records it", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "overlay.json")
		if s := loadOverlaySettings(dir, path); s.StartNoticeHidden {
			t.Fatal("a new install must show the card")
		}
		if !overlay.HasStartNotice(path) {
			t.Fatal("the card's state was not written")
		}
		// The config exists by the next start; the card is still shown.
		write(t, filepath.Join(dir, "config.json"), "{}")
		if s := loadOverlaySettings(dir, path); s.StartNoticeHidden {
			t.Fatal("the card must outlive a restart")
		}
	})
	t.Run("install from before the card", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "overlay.json")
		write(t, filepath.Join(dir, "config.json"), "{}")
		write(t, path, `{"enabled": true}`)
		if s := loadOverlaySettings(dir, path); !s.StartNoticeHidden {
			t.Fatal("an existing install must not get the card")
		}
	})
	t.Run("existing install without overlay settings", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "config.json"), "{}")
		if s := loadOverlaySettings(dir, filepath.Join(dir, "overlay.json")); !s.StartNoticeHidden {
			t.Fatal("an existing install must not get the card")
		}
	})
	t.Run("dismissed stays dismissed", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "overlay.json")
		write(t, path, `{"start_notice_hidden": true}`)
		if s := loadOverlaySettings(dir, path); !s.StartNoticeHidden {
			t.Fatal("a dismissed card came back")
		}
	})
}
