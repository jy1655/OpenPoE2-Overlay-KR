package app

import (
	"errors"
	"image"
	"log"
	"maps"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/gamesounds"
	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// The trade whisper panel: a buyer's whisper from the trade site becomes a
// card over the game with the item, the price and buttons that type the
// usual answers into the chat (invite, trade, visit, replies, kick). Nothing
// is sent without a click on a button. The cards live in memory only.
//
// The window is only as tall as its cards and takes the mouse without ever
// taking the focus (as the boxes' grips), so the game keeps the keys and
// clicks beside the cards reach the game.

// Window size in window pixels: the cards in TradeWhisperApp.svelte are this
// tall, the newest on top; older ones past the window's room wait below.
const (
	tradeWhisperWidth    = 380
	tradeWhisperCardH    = 150
	tradeWhisperPad      = 4
	tradeWhisperMaxShown = 4
	tradeWhisperKeep     = 12
)

// TradeWhisperCard is one buyer's whisper on the panel.
type TradeWhisperCard struct {
	ID      int                  `json:"id"`
	Buyer   string               `json:"buyer"`
	At      time.Time            `json:"at"`
	Whisper overlay.TradeWhisper `json:"whisper"`
	// CurrencyName is the price's currency in Korean when known.
	CurrencyName string `json:"currencyName"`
	// Value is the price in Unit ("ex", "div", "chaos": the filter's value
	// unit), 0 when the price data cannot convert it.
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
	// Sample marks the card the settings show to try the panel; its buttons
	// send nothing.
	Sample bool `json:"sample"`
}

type tradeWhisperState struct {
	mu        sync.Mutex
	cards     []TradeWhisperCard
	selected  int
	next      int
	lastSound time.Time
}

// tradeWhisperSettings are the panel's settings.
func (s *AppService) tradeWhisperSettings() overlay.TradeWhisperSettings {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlaySettings.TradeWhispers
}

// applyTradeWhisperSettings follows the settings: the log's whisper markers,
// and the panel, gone with its cards when switched off.
func (s *AppService) applyTradeWhisperSettings() {
	st := s.tradeWhisperSettings()
	s.whispers.SetWhisperPrefixes(st.IncomingPrefixes, st.OutgoingPrefixes)
	if !st.Enabled {
		s.tradeWhisper.mu.Lock()
		s.tradeWhisper.cards = nil
		s.tradeWhisper.selected = 0
		s.tradeWhisper.mu.Unlock()
	}
	s.tradeWhispersChanged()
}

// tradeWhisperArrived takes a whisper from the game's log: a received trade
// whisper becomes a card.
func (s *AppService) tradeWhisperArrived(l overlay.WhisperLine, at time.Time) {
	if !l.Incoming {
		return
	}
	st := s.tradeWhisperSettings()
	if !st.Enabled {
		return
	}
	w, ok := overlay.ParseTradeWhisper(l.Text)
	if !ok || !overlay.ValidPlayerName(l.Name) {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	id := s.addTradeWhisper(s.tradeWhisperCard(l.Name, w, at, false))
	if st.AutoHighlight && w.HasPosition {
		s.selectSaleCell(id)
	}
	s.tradeWhisperSound(st)
	s.tradeWhispersChanged()
	s.scheduleTradeWhisperHide(id, st.AutoHideSeconds)
}

// tradeWhisperCard prices w for the panel.
func (s *AppService) tradeWhisperCard(buyer string, w overlay.TradeWhisper, at time.Time, sample bool) TradeWhisperCard {
	c := TradeWhisperCard{Buyer: buyer, At: at, Whisper: w, Sample: sample}
	if w.HasPrice {
		c.CurrencyName = overlay.TradeCurrencyKorean(w.Currency)
		c.Value, c.Unit = whisperValue(s.eng.Prices(), w.Amount, w.Currency, s.eng.Config().MinValueUnit)
	}
	return c
}

// whisperValue is amount of currency in unit (the filter's value unit,
// "exalted", "divine" or "chaos") by the price data, and the unit's short
// name; 0 when the data cannot convert it.
func whisperValue(snap *prices.Snapshot, amount float64, currency, unit string) (float64, string) {
	label, rate := "ex", 1.0
	q := overlay.QuoteCurrency(snap, "Exalted Orb")
	switch unit {
	case "divine":
		label, rate = "div", q.DivineEx
	case "chaos":
		label, rate = "chaos", q.ChaosEx
	}
	if snap == nil || rate <= 0 {
		return 0, label
	}
	ex, ok := snap.ToEx(amount, currency)
	if !ok || ex <= 0 {
		return 0, label
	}
	return ex / rate, label
}

// addTradeWhisper puts c on top and returns its id. A buyer whispering
// again for the same item moves the card up instead of adding one.
func (s *AppService) addTradeWhisper(c TradeWhisperCard) int {
	t := &s.tradeWhisper
	t.mu.Lock()
	defer t.mu.Unlock()
	cards := t.cards[:0:0]
	for _, old := range t.cards {
		if old.Buyer == c.Buyer && old.Whisper.Item == c.Whisper.Item && old.Sample == c.Sample {
			continue
		}
		cards = append(cards, old)
	}
	t.next++
	c.ID = t.next
	t.cards = append([]TradeWhisperCard{c}, cards...)
	if len(t.cards) > tradeWhisperKeep {
		t.cards = t.cards[:tradeWhisperKeep]
	}
	return c.ID
}

func (s *AppService) scheduleTradeWhisperHide(id, seconds int) {
	if seconds <= 0 {
		return
	}
	time.AfterFunc(time.Duration(seconds)*time.Second, func() {
		if s.removeTradeWhisper(id) {
			s.tradeWhispersChanged()
		}
	})
}

func (s *AppService) removeTradeWhisper(id int) bool {
	t := &s.tradeWhisper
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, c := range t.cards {
		if c.ID == id {
			t.cards = append(t.cards[:i:i], t.cards[i+1:]...)
			return true
		}
	}
	return false
}

func (s *AppService) tradeWhisperSound(st overlay.TradeWhisperSettings) {
	if st.Sound == "none" || !gamesounds.Known(st.Sound) {
		return
	}
	t := &s.tradeWhisper
	t.mu.Lock()
	due := time.Since(t.lastSound) > 2*time.Second
	if due {
		t.lastSound = time.Now()
	}
	t.mu.Unlock()
	if due {
		if path, err := gamesounds.Ensure(s.meta.DataDir, st.Sound); err == nil {
			_ = playSound(path, 0)
		}
	}
}

// GetTradeWhispers returns the panel's cards, newest first.
func (s *AppService) GetTradeWhispers() []TradeWhisperCard {
	s.tradeWhisper.mu.Lock()
	defer s.tradeWhisper.mu.Unlock()
	return append([]TradeWhisperCard{}, s.tradeWhisper.cards...)
}

// TradeWhisperUnknownPrefix is the last marker the game's log put on a
// trade whisper that is in neither marker list ("" when none): what to add
// to the received markers should the Korean client write another one.
func (s *AppService) TradeWhisperUnknownPrefix() string {
	return s.whispers.UnknownWhisperPrefix()
}

// tradeWhisperSampleText is the Korean template as the trade site wrote it
// (2026-12-10), for the sample card.
const tradeWhisperSampleText = `안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 망각 선회 자수정 반지(을)를 구매하고 싶습니다 (보관함 탭 "~price 1 exalted", 위치: 왼쪽 5, 상단 14)`

// ShowTradeWhisperSample puts a sample card on the panel, to see it over
// the game and where it sits; its buttons send nothing.
func (s *AppService) ShowTradeWhisperSample() error {
	st := s.tradeWhisperSettings()
	if !st.Enabled {
		return errors.New("trade whisper panel is off")
	}
	w, _ := overlay.ParseTradeWhisper(tradeWhisperSampleText)
	id := s.addTradeWhisper(s.tradeWhisperCard("샘플_구매자", w, time.Now(), true))
	s.tradeWhispersChanged()
	s.scheduleTradeWhisperHide(id, st.AutoHideSeconds)
	return nil
}

// TradeWhisperAction does what a card's button says: "close" takes the card
// away; the others type a command or a reply to the card's buyer into the
// game's chat (overlay.TradeWhisperCommand).
func (s *AppService) TradeWhisperAction(id int, action string) error {
	if action == "close" {
		if s.removeTradeWhisper(id) {
			s.tradeWhispersChanged()
		}
		return nil
	}
	var card *TradeWhisperCard
	s.tradeWhisper.mu.Lock()
	for i := range s.tradeWhisper.cards {
		if s.tradeWhisper.cards[i].ID == id {
			c := s.tradeWhisper.cards[i]
			card = &c
		}
	}
	s.tradeWhisper.mu.Unlock()
	if card == nil {
		return errors.New("the whisper is gone")
	}
	if action == "highlight" {
		s.selectSaleCell(id)
		return nil
	}
	if action == "grid-auto" || action == "grid-normal" || action == "grid-quad" {
		s.overlayMu.Lock()
		defer s.overlayMu.Unlock()
		next := s.overlaySettings
		sides := maps.Clone(next.TradeWhispers.TabSides)
		if sides == nil {
			sides = map[string]int{}
		}
		switch action {
		case "grid-normal":
			sides[card.Whisper.Tab] = 12
		case "grid-quad":
			sides[card.Whisper.Tab] = 24
		default:
			delete(sides, card.Whisper.Tab)
		}
		next.TradeWhispers.TabSides = sides
		if err := overlay.SaveSettings(s.overlaySettingsPath, next); err != nil {
			return err
		}
		s.overlaySettings = next
		return nil
	}
	line, err := overlay.TradeWhisperCommand(action, card.Buyer, card.Whisper.Item, s.tradeWhisperSettings())
	if err != nil {
		return err
	}
	if card.Sample {
		log.Printf("trade whisper sample: would send %q", line)
		return nil
	}
	return s.typeTradeWhisperLine(line)
}

// typeTradeWhisperLine types line into the game's chat as the chat
// commands do (through the clipboard, given back afterwards), after giving
// the game the focus should it not have it.
func (s *AppService) typeTradeWhisperLine(line string) error {
	if s.app == nil {
		return errors.New("no app")
	}
	if _, ok := overlay.FocusGame(); !ok {
		return errors.New("the game is not running")
	}
	previous, hadText := s.app.Clipboard.Text()
	if !s.app.Clipboard.SetText(line) {
		return errors.New("clipboard unavailable")
	}
	overlay.PasteChatLine()
	time.Sleep(400 * time.Millisecond)
	if now, ok := s.app.Clipboard.Text(); ok && now == line && hadText {
		s.app.Clipboard.SetText(previous)
	}
	return nil
}

func (s *AppService) tradeWhispersChanged() {
	if s.app != nil {
		s.app.Event.Emit("trade-whispers", s.GetTradeWhispers())
	}
	if s.selectedWhisper().ID == 0 && s.saleCellWindow != nil {
		s.saleCellWindow.Hide()
	}
	s.syncTradeWhisperPanel()
}

// syncTradeWhisperPanel shows the panel over the game while it has cards,
// is on and the game (or a window of the app over it) is in front.
func (s *AppService) syncTradeWhisperPanel() {
	w := s.tradeWhisperWindow
	if w == nil {
		return
	}
	n := len(s.GetTradeWhispers())
	st := s.tradeWhisperSettings()
	if n == 0 || !st.Enabled || !s.boxesShown.Load() {
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	client, ok := overlay.GameClient()
	if !ok {
		return
	}
	dpi := 1.0
	if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
		dpi = float64(screen.ScaleFactor)
	}
	r := tradeWhisperRect(client, st.Corner, dpi, n)
	showOver(w, r)
	giveFocusBack(w)
}

func (s *AppService) selectSaleCell(id int) {
	s.tradeWhisper.mu.Lock()
	s.tradeWhisper.selected = id
	s.tradeWhisper.mu.Unlock()
}

func (s *AppService) selectedWhisper() TradeWhisperCard {
	t := &s.tradeWhisper
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, card := range t.cards {
		if card.ID == t.selected && card.Whisper.HasPosition {
			return card
		}
	}
	return TradeWhisperCard{}
}

// saleCell maps the whisper's one-based coordinates into physical client pixels.
// A remembered side also prevents painting a target on the wrong grid size.
func saleCell(g invscan.Grid, side, x, y int) (image.Rectangle, bool) {
	if (side != 0 && side != g.Cols) || x < 1 || y < 1 || x > g.Cols || y > g.Rows {
		return image.Rectangle{}, false
	}
	return g.Rect(x-1, y-1), true
}

// tradeWhisperRect is the panel's place for n cards in the game's client
// area at corner.
func tradeWhisperRect(client image.Rectangle, corner string, dpi float64, n int) image.Rectangle {
	n = min(max(n, 1), tradeWhisperMaxShown)
	h := tradeWhisperPad*2 + n*tradeWhisperCardH
	if strings.TrimSpace(corner) == "" {
		corner = overlay.DefaultTradeWhisperCorner
	}
	return boxRect(client, corner, 0, 0, dpi, tradeWhisperWidth, h)
}
