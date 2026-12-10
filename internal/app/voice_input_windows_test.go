package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestDictationWithoutLanguage(t *testing.T) {
	// Never open a microphone in a test. Exercise the installed Windows helper
	// only on machines without any recognizer tokens in either category.
	for _, branch := range []string{"Speech", "Speech_OneCore"} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\`+branch+`\Recognizers\Tokens`, registry.READ)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Skip("cannot inspect installed recognizers")
		}
		names, err := key.ReadSubKeyNames(-1)
		key.Close()
		if err != nil || len(names) > 0 {
			t.Skip("recognizers may be installed")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	got := koreanDictation(ctx, ctx, func() { t.Error("opened a microphone without a recognizer") })
	if got.Status != "language" || got.Text != "" {
		t.Fatalf("unexpected result %#v", got)
	}
}

func TestDictationResult(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	phrases := []string{"이 장비의", "시세는 얼마인가요"}
	if got := dictationResult(ctx, phrases, nil, nil); got.Status != "ok" || got.Text != "이 장비의 시세는 얼마인가요" {
		t.Errorf("unexpected transcript %#v", got)
	}
	if got := dictationResult(ctx, nil, nil, nil); got.Status != "empty" {
		t.Errorf("unexpected silence result %#v", got)
	}
	for _, errPair := range [][2]error{{errors.New("read"), nil}, {nil, errors.New("process")}} {
		if got := dictationResult(ctx, phrases, errPair[0], errPair[1]); got.Status != "unavailable" || got.Text != "" {
			t.Errorf("failed request returned %#v", got)
		}
	}
	cancel()
	if got := dictationResult(ctx, phrases, nil, nil); got.Status != "cancelled" || got.Text != "" {
		t.Errorf("cancelled request returned %#v", got)
	}
}
