package app

import (
	"testing"

	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func TestFreshAutoUsesKakao(t *testing.T) {
	s := &AppService{overlaySettings: overlay.DefaultSettings(), overlayClient: trade.NewInteractiveClient("Standard", 1)}
	s.applyEditionLocked()
	if got := s.overlayClient.Host(); got != trade.KakaoHost {
		t.Fatalf("fresh auto host = %s", got)
	}
}

func TestEdition(t *testing.T) {
	for _, c := range []struct {
		setting, observed string
		want              bool
	}{
		{"auto", "", true}, {"auto", "international", false}, {"auto", "kakao", true}, {"kakao", "international", true}, {"international", "", false}, {"international", "kakao", false},
	} {
		if useKakao(c.setting, c.observed) != c.want {
			t.Error(c)
		}
	}
}
