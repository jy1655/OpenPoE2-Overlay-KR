package app

import (
	"image"
	"testing"
	"time"

	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

type stashLeague struct {
	stashTrade
	league string
}

func (c *stashLeague) Host() string { return "example.test" }

func (c *stashLeague) League() string { return c.league }

func TestStashServiceUsesCurrentLeague(t *testing.T) {
	client := &stashLeague{league: "One"}
	s := newStashService(t.TempDir(), stashDependencies{}, testSettings(t), client, nil, &sharedStashDisplay{})
	first, err := s.GetStashReport()
	if err != nil {
		t.Fatal(err)
	}
	client.league = "Two"
	second, err := s.GetStashReport()
	if err != nil || first.Scope == second.Scope {
		t.Fatalf("scopes %q and %q: %v", first.Scope, second.Scope, err)
	}
}

type testWhisperLog struct{ whisperLog }

func (testWhisperLog) UnknownWhisperPrefix() string { return "from log" }

func TestTradeServiceSaleHighlight(t *testing.T) {
	var highlight saleHighlight
	s := newTradeService(t.TempDir(), salesDependencies{}, testSettings(t), nil, testWhisperLog{}, &highlight)
	if got := s.TradeWhisperUnknownPrefix(); got != "from log" {
		t.Fatal(got)
	}
	card := TradeWhisperCard{Buyer: "buyer", Whisper: overlay.TradeWhisper{Item: "Ring", HasPosition: true, X: 3, Y: 4}}
	id := s.addTradeWhisper(card)
	if err := s.TradeWhisperAction(id, "highlight"); err != nil {
		t.Fatal(err)
	}
	if got := highlight.current(); got.ID != id || got.Whisper.X != 3 {
		t.Fatal(got)
	}
	s.addTradeWhisper(card)
	if got := highlight.current(); got.ID != 0 {
		t.Fatal("replaced whisper still highlighted", got)
	}
}

type campaignWindows struct {
	boxPlacement
	campaignWorld
	events []string
}

func (*campaignWindows) eventsAvailable() bool { return true }

func (w *campaignWindows) emit(name string, _ any) { w.events = append(w.events, name) }

func (*campaignWindows) box(string) *gameBox { return nil }

func (*campaignWindows) logPath() string { return "" }

func (*campaignWindows) syncBox(string, func() bool, func(image.Rectangle) image.Rectangle) {}

func TestCampaignServiceReactsToSettings(t *testing.T) {
	store := testSettings(t)
	w := &campaignWindows{}
	s := newCampaignService(t.TempDir(), campaignDependencies{boxPlacement: w, eventOutput: w, campaignWorld: w}, store, &fakePanels{}, nil)
	if _, err := store.Update(func(v *overlay.Settings) { v.Enabled = true; v.CampaignBox = true }); err != nil {
		t.Fatal(err)
	}
	if !s.GetCampaignStatus().On || len(w.events) != 2 || w.events[0] != "campaign-status" || w.events[1] != "campaign-box-enabled" {
		t.Fatal(w.events)
	}
}

func TestEconomyServiceReadsPriceSnapshot(t *testing.T) {
	snap := &prices.Snapshot{League: "Standard", GeneratedAt: time.Unix(100, 0)}
	s := newEconomyService(t.TempDir(), func() *prices.Snapshot { return snap })
	if got := s.ExchangeArbitrage(1); got.League != snap.League || !got.Updated.Equal(snap.GeneratedAt) {
		t.Fatal(got)
	}
}
