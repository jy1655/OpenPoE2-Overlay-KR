package app

import (
	"image"
	"math"
	"testing"
	"time"

	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

func TestWhisperValueInTheFilterUnit(t *testing.T) {
	snap := &prices.Snapshot{Rates: prices.Rates{DivineEx: 200, ChaosEx: 10}, Currency: []prices.CurrencyPrice{{Name: "Orb of Annulment", APIID: "annul", ValueEx: 4}}}
	for _, c := range []struct {
		amount         float64
		currency, unit string
		want           float64
		label          string
	}{
		{2, "divine", "exalted", 400, "ex"},
		{100, "exalted", "divine", 0.5, "div"},
		{5, "annul", "chaos", 2, "chaos"},
		{5, "unknown-thing", "exalted", 0, "ex"},
	} {
		got, label := whisperValue(snap, c.amount, c.currency, c.unit)
		if math.Abs(got-c.want) > 1e-9 || label != c.label {
			t.Errorf("%v %s in %s = %v %s, want %v %s", c.amount, c.currency, c.unit, got, label, c.want, c.label)
		}
	}
	if got, _ := whisperValue(nil, 1, "divine", "exalted"); got != 0 {
		t.Errorf("without prices = %v", got)
	}
}

func TestTradeWhisperCardsNewestFirstOnePerItem(t *testing.T) {
	var s AppService
	s.initFeatures()
	at := time.Now()
	a := s.sales.addTradeWhisper(TradeWhisperCard{Buyer: "A", At: at, Whisper: overlay.TradeWhisper{Item: "Ring"}})
	s.sales.addTradeWhisper(TradeWhisperCard{Buyer: "B", At: at, Whisper: overlay.TradeWhisper{Item: "Ring"}})
	again := s.sales.addTradeWhisper(TradeWhisperCard{Buyer: "A", At: at, Whisper: overlay.TradeWhisper{Item: "Ring"}})
	cards := s.sales.GetTradeWhispers()
	if len(cards) != 2 || cards[0].ID != again || cards[0].Buyer != "A" || cards[1].Buyer != "B" {
		t.Fatalf("cards = %+v", cards)
	}
	if s.sales.removeTradeWhisper(a) {
		t.Error("the replaced card was still there")
	}
	for i := 0; i < tradeWhisperKeep+5; i++ {
		s.sales.addTradeWhisper(TradeWhisperCard{Buyer: "C", Whisper: overlay.TradeWhisper{Item: string(rune('a' + i))}})
	}
	if n := len(s.sales.GetTradeWhispers()); n != tradeWhisperKeep {
		t.Errorf("kept %d cards, want %d", n, tradeWhisperKeep)
	}
	if err := s.sales.TradeWhisperAction(9999, overlay.WhisperInvite); err == nil {
		t.Error("an action on a missing card did not fail")
	}
}

// Sent whispers and a panel switched off add no card.
func TestTradeWhisperArrivedSkipsSentAndOff(t *testing.T) {
	var s AppService
	s.initFeatures()
	text := `안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "1", 위치: 왼쪽 2, 상단 3)`
	s.settings.value.TradeWhispers.Enabled = true
	s.sales.tradeWhisperArrived(overlay.WhisperLine{Incoming: false, Name: "Me", Text: text}, time.Now())
	s.settings.value.TradeWhispers.Enabled = false
	s.sales.tradeWhisperArrived(overlay.WhisperLine{Incoming: true, Name: "Buyer", Text: text}, time.Now())
	if n := len(s.sales.GetTradeWhispers()); n != 0 {
		t.Errorf("%d cards", n)
	}
}

func TestTradeWhisperRectGrowsWithCards(t *testing.T) {
	client := image.Rect(0, 0, 1920, 1080)
	one := tradeWhisperRect(client, "top-left", 1, 1)
	many := tradeWhisperRect(client, "top-left", 1, 20)
	if one.Dx() != tradeWhisperWidth || one.Dy() != tradeWhisperPad*2+tradeWhisperCardH {
		t.Errorf("one card: %v", one)
	}
	if many.Dy() != tradeWhisperPad*2+tradeWhisperMaxShown*tradeWhisperCardH {
		t.Errorf("many cards: %v", many)
	}
	if r := tradeWhisperRect(client, "bottom-right", 1.5, 2); r.Max.X > client.Max.X || r.Max.Y > client.Max.Y || r.Dx() != int(tradeWhisperWidth*1.5) {
		t.Errorf("bottom-right at 150%%: %v", r)
	}
}
