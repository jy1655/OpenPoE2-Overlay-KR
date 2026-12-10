package app

import (
	"context"
	"errors"
	"time"

	"poe2filter/internal/session"
	"poe2filter/internal/trade"
)

func useKakao(setting, observed string) bool {
	return setting == "kakao" || (setting != "international" && observed != "international")
}

func (s *AppService) applyEditionLocked() bool {
	on := useKakao(s.overlaySettings.GameEdition, s.observedEdition)
	if s.overlayClient == nil || (s.overlayClient.Host() == trade.KakaoHost) == on {
		return false
	}
	s.recentSeller = ""
	s.overlayClient.SetKakao(on)
	return true
}

func (s *AppService) editionChanged() {
	s.refreshQuickLinks()
	s.live.StopAll()
	if s.eng != nil {
		s.eng.UpdateTradeEdition()
	}
	s.kickTradeHistory()
	s.emitBrowserAccount()
}

func (s *AppService) SaveKakaoSession(value string) error {
	if !session.Valid(value) {
		return session.ErrInvalid
	}
	probe := trade.NewInteractiveClient(s.overlayClient.League(), 1)
	probe.SetKakao(true)
	probe.SetKakaoSession(value)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sales, err := probe.TradeHistory(ctx, probe.League())
	if err != nil {
		return errors.New("카카오 거래소에서 세션을 확인할 수 없습니다.")
	}
	s.kakaoSessionMu.Lock()
	defer s.kakaoSessionMu.Unlock()
	if err := s.kakaoSession.Save(value); err != nil {
		return err
	}
	s.overlayClient.SetKakaoSession(value)
	// The session probe already fetched a page. Keep it in the Kakao archive
	// when tracking is enabled, without spending another history request.
	if on, _, _ := s.tradeHistoryOn(); on {
		_, saveErr := s.history.kakaoStore.Merge(probe.League(), sales, time.Now())
		if saveErr != nil {
			s.history.mu.Lock()
			s.history.status, s.history.err = HistoryError, saveErr.Error()
			s.history.mu.Unlock()
		}
		if s.overlayClient.Host() == trade.KakaoHost {
			s.emitTradeHistory(s.GetTradeHistory())
		}
	}
	s.live.StopAll()
	s.emitBrowserAccount()
	return nil
}

func (s *AppService) ClearKakaoSession() error {
	s.kakaoSessionMu.Lock()
	defer s.kakaoSessionMu.Unlock()
	if err := s.kakaoSession.Clear(); err != nil {
		return err
	}
	s.overlayClient.SetKakaoSession("")
	if s.overlayClient.Host() == trade.KakaoHost {
		s.live.StopAll()
	}
	s.emitBrowserAccount()
	return nil
}
