package overlay

import (
	"reflect"
	"strings"
	"testing"
)

func TestHotkeyTable(t *testing.T) {
	s := DefaultSettings()
	if err := s.DistinctHotkeys(); err != nil {
		t.Fatal(err)
	}
	fields := reflect.ValueOf(&s).Elem()
	settingsFields := map[string]*string{}
	for _, f := range reflect.VisibleFields(fields.Type()) {
		switch f.Name {
		case "PanelHotkey", "HideoutHotkey", "DndHotkey":
			continue
		}
		if strings.HasSuffix(f.Name, "Hotkey") {
			key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			settingsFields[key] = fields.FieldByIndex(f.Index).Addr().Interface().(*string)
		}
	}
	ids, keys := map[string]bool{}, map[string]bool{}
	for _, row := range HotkeyTable() {
		if row.ID == "" || ids[row.ID] || row.JSONKey == "" || keys[row.JSONKey] {
			t.Fatalf("empty or repeated id/key: %q / %q", row.ID, row.JSONKey)
		}
		ids[row.ID], keys[row.JSONKey] = true, true
		if row.Binding(&s) != row.Default {
			t.Errorf("%s default = %q, want %q", row.ID, row.Binding(&s), row.Default)
		}
		if row.Group == "" || row.LabelKey == "" || row.HintKey == "" {
			t.Errorf("%s lacks UI metadata", row.ID)
		}
		if settingsFields[row.JSONKey] != row.field(&s) {
			t.Errorf("%s accessor does not match %s", row.ID, row.JSONKey)
		}
	}
	for key := range settingsFields {
		if !keys[key] {
			t.Errorf("missing %s", key)
		}
	}
}
