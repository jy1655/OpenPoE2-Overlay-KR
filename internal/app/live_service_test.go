package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func TestStartupRestoreHonorsStopDuringDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		client := trade.NewInteractiveClient(edition.Kakao(), "Standard", 1)
		client.SetKakaoSession("test-session")
		s := &LiveSearchService{dir: dir, overlayClient: client, overlaySearches: overlay.NewSearchStore(filepath.Join(dir, "saved.json"))}
		lib, err := s.overlaySearches.Save("Boots", "", trade.EvaluateRequest{BaseType: "Boots"})
		if err != nil {
			t.Fatal(err)
		}
		id := lib.Searches[0].ID
		// Cancel an unexpected start synchronously, before the manager opens a connection.
		s.live = trade.NewLiveManager(trade.LiveOptions{Client: client, OnChange: func() { s.live.Stop(id) }})
		s.rememberLive(id, true)
		done := make(chan struct{})
		go func() {
			s.restoreLiveSearches(context.Background())
			close(done)
		}()
		synctest.Wait()
		s.StopLiveSearch(id)
		<-done
		if states := s.LiveSearches(); len(states) != 0 {
			t.Fatalf("restore started a stopped search: %v", states)
		}
	})
}

func TestLiveSearchesAreRemembered(t *testing.T) {
	s := &LiveSearchService{dir: t.TempDir()}
	s.rememberLive("a", true)
	s.rememberLive("b", true)
	s.rememberLive("a", true) // started twice: kept once
	if got := s.rememberedLive(); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("remembered %v", got)
	}
	s.rememberLive("b", false)
	if got := s.rememberedLive(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("after stop %v", got)
	}
}
