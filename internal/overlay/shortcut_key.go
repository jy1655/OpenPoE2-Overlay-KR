package overlay

import "strings"

// ShortcutKey is the Windows virtual-key code of a shortcut's main key, such
// as F in "Alt+F": letters and digits share their ASCII code. Other keys give
// 0, which means "do not wait for it".
func ShortcutKey(hotkey string) uintptr {
	parts := strings.Split(hotkey, "+")
	key := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	if len(key) != 1 {
		return 0
	}
	if c := key[0]; ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') {
		return uintptr(c)
	}
	return 0
}
