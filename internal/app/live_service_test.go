package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func TestLiveAlertDoesNotWaitForCatalog(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stats", "items", "filters", "static"} {
		content := `{"result":[]}`
		if name == "static" {
			content = `{"result":[{"entries":[{"id":"example","text":"Example Orb","image":"/orb.png"}]}]}`
		}
		if err := os.WriteFile(filepath.Join(data, "trade_"+name+".json"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var body string
	s := &LiveSearchService{
		eventOutput:     &AppService{},
		settings:        &settingsStore{value: overlay.Settings{LiveNotify: true, LiveSound: "none"}},
		overlayCatalog:  overlay.NewCatalogStore(dir),
		notify:          func(_, _, message string) { body = message },
		rememberSeller:  func(string) {},
		tagListingStats: func([]trade.EvaluatedListing) { t.Error("alert requested listing detail enrichment") },
	}
	rows := []trade.EvaluatedListing{{Item: trade.EvaluatedItem{BaseType: "Gloves"}, Amount: 3, Currency: "example"}}
	s.liveFound(trade.LiveState{ID: "watch"}, rows)
	if !strings.Contains(body, "Gloves") || !strings.Contains(body, "3 × example") {
		t.Fatalf("cold catalog should use the listing's currency ID immediately: %q", body)
	}
	if _, err := s.overlayCatalog.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.liveFound(trade.LiveState{ID: "watch"}, rows)
	if !strings.Contains(body, "3 × Example Orb") {
		t.Fatalf("cached currency label missing: %q", body)
	}
}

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
