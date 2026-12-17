package app

import (
	"strings"
	"testing"

	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

// A new listing for a live search sends a Windows notification naming the
// search, the item and its price, also with the alert sound set to silent.
func TestLiveAlertNamesSearchItemAndPriceWhenSilent(t *testing.T) {
	var calls int
	var title, body string
	s := &LiveSearchService{
		eventOutput:    &AppService{},
		settings:       &settingsStore{value: overlay.Settings{LiveNotify: true, LiveSound: "none"}},
		overlayCatalog: overlay.NewCatalogStore(t.TempDir()),
		notify:         func(_, gotTitle, message string) { calls++; title, body = gotTitle, message },
		rememberSeller: func(string) {},
	}
	ring := trade.EvaluatedListing{Item: trade.EvaluatedItem{Name: "파멸 고리", BaseType: "Ruby Ring"}, Amount: 2, Currency: "divine"}
	s.liveFound(trade.LiveState{ID: "watch", Name: "내 반지 검색"}, []trade.EvaluatedListing{ring})
	if calls != 1 || !strings.Contains(title, "내 반지 검색") || !strings.Contains(body, "파멸 고리") || !strings.Contains(body, "2 × divine") {
		t.Fatalf("%d notifications, title %q, body %q", calls, title, body)
	}
	other := ring
	other.Amount = 3
	s.liveFound(trade.LiveState{ID: "watch", Name: "내 반지 검색"}, []trade.EvaluatedListing{ring, other})
	// The count leads the message ("2 new listings · …" or "새 매물 2건 · …").
	if calls != 2 || !strings.Contains(title, "내 반지 검색") || !strings.Contains(strings.SplitN(body, "·", 2)[0], "2") || !strings.Contains(body, "파멸 고리 — 2 × divine") {
		t.Fatalf("several listings: %d notifications, title %q, body %q", calls, title, body)
	}
}
