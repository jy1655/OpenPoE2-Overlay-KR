package app

import (
	"testing"

	"poe2filter/internal/overlay"
)

// noticeShown is the main panel's condition for the local collection notice
// (App.svelte: observe_listings && !observe_notice_seen).
func noticeShown(s overlay.Settings) bool { return s.ObserveListings && !s.ObserveNoticeSeen }

// The notice about local price collection shows on a first start, and either
// of its buttons answers it for good: OK keeps collecting, the other turns
// collection off. The answer survives a restart.
func TestCollectionNoticeIsAnsweredOnce(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answer  map[string]any
		collect bool
	}{
		{"ok", map[string]any{"observe_notice_seen": true}, true},
		{"turn off", map[string]any{"observe_listings": false, "observe_notice_seen": true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testSettings(t)
			if !noticeShown(s.Get()) {
				t.Fatal("a first start does not show the notice")
			}
			if _, err := s.patch(tc.answer); err != nil {
				t.Fatal(err)
			}
			restarted := overlay.LoadSettings(s.path)
			if noticeShown(restarted) || restarted.ObserveListings != tc.collect {
				t.Fatalf("after a restart: notice %t, collecting %t, want no notice and collecting %t",
					noticeShown(restarted), restarted.ObserveListings, tc.collect)
			}
		})
	}
}
