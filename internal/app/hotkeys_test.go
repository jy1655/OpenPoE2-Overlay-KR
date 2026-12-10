package app

import (
	"poe2filter/internal/overlay"
	"testing"
)

func TestOverlayShortcutRegistration(t *testing.T) {
	s := overlay.DefaultSettings()
	s.SpeedrunBox = true
	s.InventoryScan = overlay.ScanManual
	s.ExpeditionResetHotkey = "F12"
	actions := new(AppService).hotkeyActions()
	rows := overlay.HotkeyTable()
	if len(actions) != len(rows) {
		t.Fatalf("%d actions for %d rows", len(actions), len(rows))
	}
	var called string
	for _, row := range rows {
		if actions[row.ID] == nil {
			t.Fatalf("%s missing an action", row.ID)
		}
		actions[row.ID] = func() { called = row.ID }
	}
	if list := overlayShortcuts(s, actions); len(list) != 0 {
		t.Fatal("disabled overlay registered shortcuts")
	}
	s.Enabled = true
	check := func() {
		t.Helper()
		list := overlayShortcuts(s, actions)
		for _, row := range rows {
			if row.Binding(&s) == "" || row.ID == "speedrun" && !s.SpeedrunBox || row.ID == "inventory_scan" && s.InventoryScan == overlay.ScanOff {
				continue
			}
			if len(list) == 0 || list[0].key != row.Binding(&s) {
				t.Fatalf("missing or out of order: %s", row.ID)
			}
			list[0].action()
			if called != row.ID {
				t.Fatalf("%s called %s", row.ID, called)
			}
			list = list[1:]
		}
		if len(list) != 0 {
			t.Errorf("%d extra registrations", len(list))
		}
	}
	check()
	s.SpeedrunBox = false
	s.InventoryScan = overlay.ScanOff
	s.ExpeditionResetHotkey = ""
	check()
}
