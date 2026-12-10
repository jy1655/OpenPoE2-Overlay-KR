package app

import (
	"context"
	"errors"
	"time"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/session"
	"poe2filter/internal/trade"
)

func (s *AppService) applyEditionLocked(observed string) bool {
	if s.editions == nil || !s.editions.Update(s.settings.Get().GameEdition, observed) {
		return false
	}
	s.recentSeller = ""
	return true
}

func (s *AppService) editionChanged() {
	s.resetLiveSession()
	s.refreshQuickLinks()
	s.sales.kickTradeHistory()
	s.emitBrowserAccount()
}

func (s *AppService) resetLiveSession() {
	s.live.StopAll()
	if s.eventsAvailable() {
		s.emit("live-reset", nil)
	}
}

func (s *AppService) SaveKakaoSession(value string) error {
	if !session.Valid(value) {
		return session.ErrInvalid
	}
	probe := trade.NewInteractiveClient(edition.Kakao(), s.overlayClient.League(), 1)
	probe.SetKakaoSession(value)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sales, err := probe.TradeHistory(ctx, probe.League())
	if err != nil {
		return errors.New("카카오 거래소에서 세션을 확인할 수 없습니다.")
	}
	name := kakaoAccountName(ctx, value)
	s.kakaoSessionMu.Lock()
	defer s.kakaoSessionMu.Unlock()
	if err := s.kakaoSession.SaveAccount(value, name); err != nil {
		return err
	}
	if s.overlayClient.SetKakaoSession(value) && s.overlayClient.Edition().ID() == edition.Kakao().ID() {
		s.resetLiveSession()
	}
	s.sales.recordProbedSales(probe.Edition(), probe.League(), sales)
	s.emitBrowserAccount()
	return nil
}

func (s *AppService) ClearKakaoSession() error {
	s.kakaoSessionMu.Lock()
	defer s.kakaoSessionMu.Unlock()
	if err := s.kakaoSession.Clear(); err != nil {
		return err
	}
	if s.overlayClient.SetKakaoSession("") && s.overlayClient.Edition().ID() == edition.Kakao().ID() {
		s.resetLiveSession()
	}
	s.emitBrowserAccount()
	return nil
}

func (s *AppService) subscribeEdition(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.GameEdition == next.GameEdition {
			return
		}
		s.overlayMu.Lock()
		changed := s.applyEditionLocked("")
		s.overlayMu.Unlock()
		if changed {
			s.editionChanged()
		}
	})
}
