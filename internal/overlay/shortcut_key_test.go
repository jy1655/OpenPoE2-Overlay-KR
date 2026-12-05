package overlay

import "testing"

func TestShortcutKey(t *testing.T) {
	for hotkey, want := range map[string]uintptr{
		"Alt+F": 'F', "alt+e": 'E', "Ctrl+Shift+7": '7', " Alt + Q ": 'Q',
		"F9": 0, "Alt+Space": 0, "": 0,
	} {
		if got := ShortcutKey(hotkey); got != want {
			t.Errorf("ShortcutKey(%q) = %d, want %d", hotkey, got, want)
		}
	}
}
