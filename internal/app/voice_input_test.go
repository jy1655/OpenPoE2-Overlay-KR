package app

import (
	"context"
	"path/filepath"
	"testing"

	"poe2filter/internal/overlay"
)

func TestVoiceOptInAndFinish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlay.json")

	s := AppService{settings: settingsStore{path: path, value: overlay.LoadSettings(path)}}
	if got := s.RecognizeVoiceInput(t.Context(), "run"); got.Status != "unavailable" {
		t.Fatalf("voice enabled without opt-in: %#v", got)
	}
	if _, err := s.SaveOverlaySettings(map[string]any{"ai_voice_input": true}); err != nil {
		t.Fatal(err)
	}
	if !overlay.LoadSettings(path).AIVoiceInput {
		t.Fatal("voice opt-in lost on reload")
	}

	active, cancel := context.WithCancel(t.Context())
	finish, requestFinish := context.WithCancel(active)
	defer cancel()
	defer requestFinish()
	s.voice.id, s.voice.cancel, s.voice.finish = "current", cancel, requestFinish
	s.FinishVoiceInput("previous")
	if finish.Err() != nil {
		t.Fatal("stale request stopped current microphone")
	}
	s.FinishVoiceInput("current")
	if finish.Err() == nil || active.Err() != nil {
		t.Fatal("finish must finalize the current phrase without aborting")
	}
	s.voice.abort()
	if active.Err() == nil {
		t.Fatal("microphone still open after abort")
	}
}
