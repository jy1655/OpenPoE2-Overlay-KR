package app

import (
	"math"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// whisperDesk is what the trade whisper panel needs around it: prices in
// the filter's unit, no windows, and the chat lines it would type.
type whisperDesk struct {
	*campaignWindows
	typed []string
}

func (*whisperDesk) prices() *prices.Snapshot {
	return &prices.Snapshot{Rates: prices.Rates{DivineEx: 200, ChaosEx: 10}}
}
func (*whisperDesk) valueUnit() string { return "divine" }

func newWhisperDesk(t *testing.T, log whisperLog) (*TradeService, *whisperDesk, *settingsStore) {
	t.Helper()
	store := testSettings(t)
	d := &whisperDesk{campaignWindows: &campaignWindows{}}
	var highlight saleHighlight
	s := newTradeService(t.TempDir(), salesDependencies{boxPlacement: d, eventOutput: d, priceData: d,
		hidePanel: func() {}, syncGrip: func(string) {},
		typeTradeWhisperLine: func(line string) error { d.typed = append(d.typed, line); return nil },
	}, store, nil, log, &highlight)
	if _, err := store.Update(func(v *overlay.Settings) {
		v.TradeWhispers.Enabled = true
		v.TradeWhispers.Sound = "none"
		v.TradeWhispers.AutoHideSeconds = 0
	}); err != nil {
		t.Fatal(err)
	}
	return s, d, store
}

const koreanTrade = `안녕하세요, 400 exalted(으)로 올려놓은 Standard 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "판매", 위치: 왼쪽 5, 상단 14)`

// A trade whisper the Korean client logs in KakaoClient.txt becomes a card
// with the item, the price and its currency, the price in the filter's
// unit, the tab, the place and the time; one the player sent does not,
// and a marker in neither list is reported to the settings.
func TestKakaoLogTradeWhisperBecomesACard(t *testing.T) {
	var w overlay.Whispers
	s, _, store := newWhisperDesk(t, &w)
	path, add := kakaoLog(t, "2026/12/10 21:00:00 ***** LOG FILE OPENING *****")
	w.SetOnWhisper(s.tradeWhisperArrived) // as ServiceStartup wires it
	w.Follow(path)
	defer w.Follow("")
	time.Sleep(600 * time.Millisecond) // the follower starts at the log's end
	add("2026/12/10 21:01:05 1 2 [INFO Client 1] @발신 판매자: "+koreanTrade,
		"2026/12/10 21:01:09 1 2 [INFO Client 1] @귓속말 누군가: "+koreanTrade,
		"2026/12/10 21:01:10 1 2 [INFO Client 1] @수신 <길드> 구매자_1: "+koreanTrade)
	deadline := time.Now().Add(5 * time.Second)
	for len(s.GetTradeWhispers()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	// Give a late line the same chance to be (wrongly) taken.
	time.Sleep(600 * time.Millisecond)
	cards := s.GetTradeWhispers()
	if len(cards) != 1 {
		t.Fatalf("%d cards: %+v", len(cards), cards)
	}
	c := cards[0]
	at := time.Date(2026, 12, 10, 21, 1, 10, 0, time.Local)
	wh := c.Whisper
	if c.Buyer != "구매자_1" || !c.At.Equal(at) || wh.Item != "별의 반지" || wh.Amount != 400 || wh.Currency != "exalted" ||
		wh.Tab != "판매" || !wh.HasPosition || wh.X != 5 || wh.Y != 14 {
		t.Fatalf("card %+v", c)
	}
	if c.CurrencyName == "" || c.CurrencyName != overlay.TradeCurrencyKorean("exalted") || c.Unit != "div" || math.Abs(c.Value-2) > 1e-9 {
		t.Fatalf("price on the card: %q %v %s", c.CurrencyName, c.Value, c.Unit)
	}
	if got := s.TradeWhisperUnknownPrefix(); got != "@귓속말" {
		t.Fatalf("unknown marker %q", got)
	}

	// The marker written into the settings' received list counts from then on.
	if _, err := store.Update(func(v *overlay.Settings) {
		v.TradeWhispers.IncomingPrefixes = append(v.TradeWhispers.IncomingPrefixes, "@귓속말")
	}); err != nil {
		t.Fatal(err)
	}
	add("2026/12/10 21:02:00 1 2 [INFO Client 1] @귓속말 누군가: " + strings.Replace(koreanTrade, "별의 반지", "황금 반지", 1))
	deadline = time.Now().Add(5 * time.Second)
	for len(s.GetTradeWhispers()) < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if cards := s.GetTradeWhispers(); len(cards) != 2 || cards[0].Buyer != "누군가" || cards[0].Whisper.Item != "황금 반지" {
		t.Fatalf("after adding the marker: %+v", cards)
	}
}

// Each button of a card types its command or reply into the game's chat,
// to the card's buyer; the sample card's buttons type nothing.
func TestWhisperCardButtonsTypeTheirCommands(t *testing.T) {
	s, d, _ := newWhisperDesk(t, &overlay.Whispers{})
	w, ok := overlay.ParseTradeWhisper(koreanTrade)
	if !ok {
		t.Fatal("the Korean template did not parse")
	}
	id := s.addTradeWhisper(TradeWhisperCard{Buyer: "구매자_1", Whisper: w})
	want := map[string]string{
		overlay.WhisperInvite:  "/invite 구매자_1",
		overlay.WhisperTrade:   "/tradewith 구매자_1",
		overlay.WhisperHideout: "/hideout 구매자_1",
		overlay.WhisperKick:    "/kick 구매자_1",
		overlay.WhisperWait:    "@구매자_1 " + overlay.DefaultTradeWhisperWait,
	}
	for action, line := range want {
		d.typed = nil
		if err := s.TradeWhisperAction(id, action); err != nil || len(d.typed) != 1 || d.typed[0] != line {
			t.Errorf("%s typed %q, %v; want %q", action, d.typed, err, line)
		}
	}
	d.typed = nil
	if err := s.TradeWhisperAction(id, overlay.WhisperSold); err != nil || len(d.typed) != 1 ||
		!strings.HasPrefix(d.typed[0], "@구매자_1 ") || !strings.Contains(d.typed[0], "별의 반지") {
		t.Errorf("sold reply %q, %v", d.typed, err)
	}

	d.typed = nil
	if err := s.ShowTradeWhisperSample(); err != nil {
		t.Fatal(err)
	}
	sample := s.GetTradeWhispers()[0]
	if !sample.Sample || sample.Whisper.Item == "" || !sample.Whisper.HasPosition {
		t.Fatalf("sample card %+v", sample)
	}
	for action := range want {
		if err := s.TradeWhisperAction(sample.ID, action); err != nil {
			t.Fatal(err)
		}
	}
	if len(d.typed) != 0 {
		t.Fatalf("the sample card typed %q", d.typed)
	}
}

// A card goes by itself after the auto-hide time.
func TestWhisperCardHidesAfterItsTime(t *testing.T) {
	s, _, store := newWhisperDesk(t, &overlay.Whispers{})
	if _, err := store.Update(func(v *overlay.Settings) { v.TradeWhispers.AutoHideSeconds = 1 }); err != nil {
		t.Fatal(err)
	}
	s.tradeWhisperArrived(overlay.WhisperLine{Incoming: true, Name: "구매자_1", Text: koreanTrade}, time.Now())
	if len(s.GetTradeWhispers()) != 1 {
		t.Fatal("no card")
	}
	time.Sleep(500 * time.Millisecond)
	if len(s.GetTradeWhispers()) != 1 {
		t.Fatal("the card went before its second")
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(s.GetTradeWhispers()) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the card stayed past its time")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
