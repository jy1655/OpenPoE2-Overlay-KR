package overlay

import "testing"

func TestPanelDismissKeys(t *testing.T) {
	for _, key := range []uint32{'W', 'A', 'S', 'D', 0x25, 0x26, 0x27, 0x28, 0x1b} {
		if !dismissesPanel(key) {
			t.Errorf("key %#x did not dismiss labels", key)
		}
	}
	for _, key := range []uint32{'Q', 'E', 0x12, 0x10} {
		if dismissesPanel(key) {
			t.Errorf("unrelated key %#x dismissed labels", key)
		}
	}
}
