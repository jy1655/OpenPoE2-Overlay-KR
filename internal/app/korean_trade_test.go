package app

import (
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func TestObservedEditionChangesClientsOnce(t *testing.T) {
	settings := overlay.DefaultSettings()
	source := edition.NewSource(settings.GameEdition, "")
	s := &AppService{editions: source, settings: settingsStore{value: settings}, overlayClient: trade.NewInteractiveClient(source, "Standard", 1)}
	scanner := trade.NewClient(source, "Standard", 1)
	stash := s.overlayClient.PublicReader()
	if s.overlayClient.Edition().ID() != "kakao" {
		t.Fatal("fresh auto did not select Kakao")
	}
	if !s.applyEditionLocked("international") || s.applyEditionLocked("") {
		t.Fatal("expected one edition change")
	}
	if s.overlayClient.Edition().ID() != "international" || scanner.Edition().ID() != "international" || stash.Edition().ID() != "kakao" {
		t.Fatal("interactive and scanner clients should follow the source, while the stash reader stays pinned")
	}
}
