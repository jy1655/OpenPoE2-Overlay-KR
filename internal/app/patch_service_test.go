package app

import "testing"

func TestPatchNotificationAndDownloadPreferenceAcrossStarts(t *testing.T) {
	meta := Meta{DataDir: t.TempDir()}
	first := &UpdateService{meta: meta}
	first.initPatch()
	calls := 0
	notify := func(id, title, body string) {
		if id != "game-patch" {
			t.Fatal(id)
		}
		calls++
	}
	first.notify = notify
	first.recordGamePatch("0.5.9", 1)
	first.recordGamePatch("0.5.9", 2)
	if first.AutoDownloadUpdates() {
		t.Fatal("auto download should be opt-in")
	}
	if err := first.SetAutoDownloadUpdates(true); err != nil {
		t.Fatal(err)
	}
	second := &UpdateService{meta: meta}
	second.initPatch()
	second.notify = notify
	second.recordGamePatch("0.5.9", 2)
	if calls != 1 || !second.AutoDownloadUpdates() {
		t.Fatal("state lost on restart", calls)
	}
	second.recordGamePatch("0.5.10", 3)
	if calls != 2 {
		t.Fatal("new patch not announced")
	}
	if err := second.SetAutoDownloadUpdates(false); err != nil || first.AutoDownloadUpdates() {
		t.Fatal("download preference not cleared", err)
	}
}
