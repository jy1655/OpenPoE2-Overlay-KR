package app

import (
	"context"
	"sync"
	"time"
)

// A single active request owns the recognizer. Finishing asks SAPI for the
// last phrase; cancellation (hide, new card, disabled setting) discards it.
type voiceInput struct {
	mu     sync.Mutex
	id     string
	cancel context.CancelFunc
	finish context.CancelFunc
}

type VoiceResult struct {
	Status string `json:"status"`
	Text   string `json:"text,omitempty"`
}

func (v *voiceInput) abort() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.cancel != nil {
		v.cancel()
	}
}

func (s *AppService) FinishVoiceInput(id string) {
	s.voice.mu.Lock()
	defer s.voice.mu.Unlock()
	if id == s.voice.id && s.voice.finish != nil {
		s.voice.finish()
	}
}

func (s *AppService) RecognizeVoiceInput(ctx context.Context, id string) VoiceResult {
	v := &s.voice
	v.mu.Lock()
	if id == "" || v.cancel != nil || !s.GetOverlaySettings().AIVoiceInput {
		v.mu.Unlock()
		return VoiceResult{Status: "unavailable"}
	}
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	finish, requestFinish := context.WithCancel(ctx)
	v.id, v.cancel, v.finish = id, cancel, requestFinish
	v.mu.Unlock()
	defer func() {
		v.mu.Lock()
		defer v.mu.Unlock()
		cancel()
		requestFinish()
		v.id, v.cancel, v.finish = "", nil, nil
	}()
	return koreanDictation(ctx, finish, func() {
		if s.overlayWindow != nil {
			s.overlayWindow.EmitEvent("ai-voice-ready", id)
		}
	})
}
