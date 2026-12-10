package app

import (
	"context"
	"errors"
	"image"
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
	"poe2filter/internal/tradehistory"
)

type whisperLog interface {
	SessionStart() time.Time
	UnknownWhisperPrefix() string
	SetWhisperPrefixes([]string, []string)
}
type salesDependencies struct {
	boxPlacement
	eventOutput
	priceData
	hidePanel            func()
	syncGrip             func(string)
	typeTradeWhisperLine func(string) error
}
type TradeService struct {
	salesDependencies
	settings      settingsAccess
	overlayClient salesTrade
	dataDir       string
	history       tradeHistoryState
	trackerWindow application.Window
	whispers      whisperLog
	tradeWhisper  tradeWhisperState
	selection     *saleHighlight
}

func newTradeService(dir string, deps salesDependencies, settings settingsAccess, client salesTrade, log whisperLog, selection *saleHighlight) *TradeService {
	s := &TradeService{
		salesDependencies: deps,
		dataDir:           dir, settings: settings, overlayClient: client,
		whispers: log, selection: selection,
		history: tradeHistoryState{
			stores:   newHistoryStores(dir),
			appStart: time.Now(),
			kick:     make(chan struct{}, 1),
		},
	}
	s.subscribeHistory(settings)
	s.subscribeWhispers(settings)
	return s
}

type salesTrade interface {
	Edition() edition.Edition
	League() string
	SignedIn() bool
	HistoryNextIn() time.Duration
	TradeHistoryForEdition(context.Context, string, edition.Edition) ([]trade.HistorySale, error)
}

// The trade history follows the account's merchant sales. The trade site
// answers only signed in and allows 15 requests in three hours per account
// (shared with the player's own visits to the site's history page; the
// client uses at most 80% of it, 12), so it is asked:
//
//   - shortly after start;
//   - after Ange speaks in the game's log (a sale or a listing change), at
//     most once per tradeHistoryAngeGap: 3 h / 15 min = 12 requests at most.
//     A line inside the gap, or one met by a full quota, is put off, not
//     dropped, so a sale shows within about tradeHistoryAngeGap;
//   - as a fallback, when nothing was asked for tradeHistoryFallback (sales
//     made while the game is closed write nothing to its log).
const (
	tradeHistoryFirst     = 20 * time.Second
	tradeHistoryAfterAnge = 45 * time.Second
	tradeHistoryAngeGap   = 15 * time.Minute
	tradeHistoryFallback  = 60 * time.Minute
	tradeHistoryCheck     = 5 * time.Minute
)

// Trade history states shown by the window and the overlay.
const (
	HistoryOff       = "off"       // following is switched off
	HistorySignedOut = "signedOut" // no pathofexile.com session, or it expired
	HistoryWait      = "wait"      // the quota has no room; NextInSec says when
	HistoryError     = "error"     // the site did not answer
	HistoryOK        = "ok"
)

type tradeHistoryState struct {
	mu       sync.Mutex
	stores   map[string]*tradehistory.Store
	appStart time.Time
	status   string
	err      string
	fetching bool
	// The in-flight request may finish after the player cleared its host.
	fetchingStore *tradehistory.Store
	// lastTry is when a request last went out; lastAnge when a merchant
	// line last led to one.
	lastTry  time.Time
	lastAnge time.Time
	kick     chan struct{}
	// ange is the delayed request after a merchant line.
	ange *time.Timer
}

// TradeSale is one sale with its worth at today's rates.
type TradeSale struct {
	trade.HistorySale
	// ValueEx is 0 when the currency has no rate.
	ValueEx float64 `json:"valueEx"`
}

// TradeHistoryView is what the tracker window and the earnings overlay show.
// Session counts from the game's start (SessionStart, Unix ms), Today from
// local midnight, League from the first sale kept for the league.
type TradeHistoryView struct {
	Enabled       bool               `json:"enabled"`
	SignedIn      bool               `json:"signedIn"`
	League        string             `json:"league"`
	Status        string             `json:"status"`
	Error         string             `json:"error,omitempty"`
	Fetching      bool               `json:"fetching"`
	FetchedAt     int64              `json:"fetchedAt"`
	NextInSec     int                `json:"nextInSec"`
	SessionStart  int64              `json:"sessionStart"`
	Session       tradehistory.Total `json:"session"`
	Today         tradehistory.Total `json:"today"`
	LeagueTotal   tradehistory.Total `json:"leagueTotal"`
	DivineEx      float64            `json:"divineEx"`
	Sales         []TradeSale        `json:"sales"`
	Overlay       bool               `json:"overlay"`
	OverlayCorner string             `json:"overlayCorner"`
	// Placing is set while the player drags the overlay to its place.
	Placing bool `json:"placing"`
}

func newHistoryStores(dir string) map[string]*tradehistory.Store {
	stores := make(map[string]*tradehistory.Store)
	for _, ed := range []edition.Edition{edition.Kakao(), edition.International()} {
		stores[ed.ID()] = tradehistory.New(filepath.Join(dir, ed.HistoryDir()))
	}
	return stores
}

func (s *TradeService) recordProbedSales(ed edition.Edition, league string, sales []trade.HistorySale) {
	if on, _, _ := s.tradeHistoryOn(); !on {
		return
	}
	h := &s.history
	h.mu.Lock()
	if _, err := h.stores[ed.ID()].Merge(league, sales, time.Now()); err != nil {
		h.status, h.err = HistoryError, err.Error()
	}
	h.mu.Unlock()
	if s.overlayClient.Edition().ID() == ed.ID() {
		s.emitTradeHistory(s.GetTradeHistory())
	}
}

func (s *TradeService) tradeHistoryOn() (history, overlayOn bool, corner string) {
	st := s.settings.Get()
	return st.TradeHistory, st.TradeHistory && st.EarningsOverlay, st.EarningsCorner
}

// sessionStart is when this game session began: the game's own start from
// its log, or the app's start when the log has not been read yet.
func (s *TradeService) sessionStart() time.Time {
	if at := s.whispers.SessionStart(); !at.IsZero() {
		return at
	}
	return s.history.appStart
}

// GetTradeHistory returns the kept sales of the current league and their
// totals.
func (s *TradeService) GetTradeHistory() TradeHistoryView {
	on, overlayOn, corner := s.tradeHistoryOn()
	league := s.overlayClient.League()
	h := &s.history
	h.mu.Lock()
	status, errText, fetching := h.status, h.err, h.fetching
	h.mu.Unlock()
	v := TradeHistoryView{
		Enabled: on, SignedIn: s.overlayClient.SignedIn(), League: league,
		Status: status, Error: errText, Fetching: fetching,
		Overlay: overlayOn, OverlayCorner: corner, Placing: s.box("earnings").isPlacing(),
	}
	if !on {
		v.Status = HistoryOff
	} else if !v.SignedIn {
		v.Status = HistorySignedOut
	}
	store := h.stores[s.overlayClient.Edition().ID()]
	sales, at, readErr := store.Read(league)
	if readErr != nil {
		v.Status, v.Error = HistoryError, readErr.Error()
	}
	if !at.IsZero() {
		v.FetchedAt = at.UnixMilli()
	}
	v.NextInSec = int((s.overlayClient.HistoryNextIn() + time.Second - 1) / time.Second)

	snap := s.prices()
	toEx := func(amount float64, currency string) (float64, bool) {
		if snap == nil {
			return 0, false
		}
		return snap.ToEx(amount, currency)
	}
	if snap != nil {
		v.DivineEx = snap.Rates.DivineEx
	}

	v.Sales = make([]TradeSale, len(sales))
	for i, sale := range sales {
		v.Sales[i].HistorySale = sale
		v.Sales[i].ValueEx, _ = toEx(sale.Amount, sale.Currency)
	}
	start := s.sessionStart()
	v.SessionStart = start.UnixMilli()
	now := time.Now()
	v.Session = tradehistory.Sum(sales, start, toEx)
	v.Today = tradehistory.Sum(sales, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), toEx)
	v.LeagueTotal = tradehistory.Sum(sales, time.Time{}, toEx)
	return v
}

// GetSalesReport uses the same current exchange rates as the tracker.
func (s *TradeService) GetSalesReport(league, from, to string) (tradehistory.Report, error) {
	store := s.history.stores[s.overlayClient.Edition().ID()]
	if league == "" {
		league = s.overlayClient.League()
	}
	unit := s.valueUnit()
	if unit != "divine" && unit != "chaos" {
		unit = "exalted"
	}
	snap := s.prices()
	report, err := store.Report(league, from, to, time.Local, func(amount float64, currency string) (float64, bool) {
		if currency == unit {
			return amount, true
		}
		if snap == nil {
			return 0, false
		}
		rate, ok := snap.ToEx(1, unit)
		if !ok || rate <= 0 {
			return 0, false
		}
		ex, ok := snap.ToEx(amount, currency)
		return ex / rate, ok
	})
	report.Unit = unit
	return report, err
}

// RefreshTradeHistory asks the trade site now, when the quota allows.
func (s *TradeService) RefreshTradeHistory() TradeHistoryView {
	s.fetchTradeHistory()
	return s.GetTradeHistory()
}

// ClearTradeHistory forgets the kept sales of every league.
func (s *TradeService) ClearTradeHistory() (TradeHistoryView, error) {
	h := &s.history
	h.mu.Lock()
	store := h.stores[s.overlayClient.Edition().ID()]
	err := store.Clear()
	if err == nil && h.fetchingStore == store {
		h.fetchingStore = nil
	}
	h.mu.Unlock()
	view := s.GetTradeHistory()
	s.emitTradeHistory(view)
	return view, err
}

// fetchTradeHistory runs one request and merges the answer.
func (s *TradeService) fetchTradeHistory() {
	if on, _, _ := s.tradeHistoryOn(); !on {
		return
	}
	h := &s.history
	h.mu.Lock()
	if h.fetching {
		h.mu.Unlock()
		return
	}
	ed := s.overlayClient.Edition()
	h.fetchingStore = h.stores[ed.ID()]
	h.fetching = true
	h.mu.Unlock()
	s.emitTradeHistory(s.GetTradeHistory())

	league := s.overlayClient.League()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	sales, err := s.overlayClient.TradeHistoryForEdition(ctx, league, ed)
	var waited *trade.HistoryWaitError
	if !errors.As(err, &waited) && !errors.Is(err, trade.ErrSignedOut) {
		h.mu.Lock()
		h.lastTry = time.Now()
		h.mu.Unlock()
	}
	cancel()
	status, errText := HistoryOK, ""
	var wait *trade.HistoryWaitError
	switch {
	case errors.Is(err, trade.ErrSignedOut):
		status = HistorySignedOut
	case errors.As(err, &wait):
		status = HistoryWait
	case err != nil:
		status, errText = HistoryError, err.Error()
		log.Printf("trade history: %v", err)
	default:
		h.mu.Lock()
		if store := h.fetchingStore; store != nil {
			if _, mergeErr := store.Merge(league, sales, time.Now()); mergeErr != nil {
				status, errText = HistoryError, mergeErr.Error()
				log.Printf("trade history: save: %v", mergeErr)
			}
		}
		h.mu.Unlock()
	}
	h.mu.Lock()
	h.fetchingStore = nil
	h.fetching, h.status, h.err = false, status, errText
	h.mu.Unlock()
	s.emitTradeHistory(s.GetTradeHistory())
}

func (s *TradeService) emitTradeHistory(view TradeHistoryView) {
	if s.eventsAvailable() {
		s.emit("trade-history", view)
	}
}

// tradeHistoryLoop asks the site after start, when kicked, and when
// nothing was asked for tradeHistoryFallback.
func (s *TradeService) tradeHistoryLoop() {
	first := time.NewTimer(tradeHistoryFirst)
	check := time.NewTicker(tradeHistoryCheck)
	defer check.Stop()
	for {
		select {
		case <-first.C:
		case <-s.history.kick:
		case <-check.C:
			s.history.mu.Lock()
			idle := time.Since(s.history.lastTry) >= tradeHistoryFallback
			s.history.mu.Unlock()
			if !idle {
				continue
			}
		}
		s.fetchTradeHistory()
	}
}

func (s *TradeService) kickTradeHistory() {
	select {
	case s.history.kick <- struct{}{}:
	default:
	}
}

// merchantSpoke follows a line of Ange in the game's log: a sale (or a
// listing change) the history may now show. One request covers a run of
// such lines; a line inside the gap waits for its end.
func (s *TradeService) merchantSpoke() {
	if on, _, _ := s.tradeHistoryOn(); !on {
		return
	}
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ange != nil {
		return
	}
	h.ange = time.AfterFunc(angeDelay(time.Since(h.lastAnge)), s.angeRequest)
}

// angeDelay is how long a merchant line waits for its request, sinceLast
// after the last such request.
func angeDelay(sinceLast time.Duration) time.Duration {
	return max(tradeHistoryAfterAnge, tradeHistoryAngeGap-sinceLast)
}

// angeRequest sends the request a merchant line waited for, or puts it off
// until the quota has room.
func (s *TradeService) angeRequest() {
	h := &s.history
	if wait := s.overlayClient.HistoryNextIn(); wait > 0 {
		h.mu.Lock()
		h.ange = time.AfterFunc(wait+5*time.Second, s.angeRequest)
		h.mu.Unlock()
		return
	}
	h.mu.Lock()
	h.ange, h.lastAnge = nil, time.Now()
	h.mu.Unlock()
	s.kickTradeHistory()
}

// applyTradeHistory follows a change of the tracker settings.
func (s *TradeService) applyTradeHistory(old, next overlay.Settings) {
	if next.TradeHistory && !old.TradeHistory {
		s.kickTradeHistory()
	}
	s.emitTradeHistory(s.GetTradeHistory())
	s.syncEarningsOverlay()
}

// ShowTracker opens the tracker window.
func (s *TradeService) ShowTracker() {
	if s.trackerWindow == nil {
		return
	}
	s.hidePanel()
	s.trackerWindow.Show()
	s.trackerWindow.UnMinimise()
	s.trackerWindow.Focus()
}

// toggleTracker is the tracker shortcut: it opens the window, or closes it
// when open.
func (s *TradeService) toggleTracker() {
	if s.trackerWindow == nil {
		return
	}
	if s.trackerWindow.IsVisible() && !s.trackerWindow.IsMinimised() {
		s.trackerWindow.Hide()
		return
	}
	s.ShowTracker()
}

// The earnings overlay's size in window pixels.
const (
	earningsWidth  = 172
	earningsHeight = 46
)

// Placing the overlay: it stops letting clicks through and stays up over the
// game while the player drags it; saving keeps its place as a share of the
// game's client area.
const (
	PlaceOK     = ""
	PlaceNoGame = "noGame" // the game is not running
)

// PlaceEarnings starts placing the earnings overlay over the game.
func (s *TradeService) PlaceEarnings() string {
	if !s.box("earnings").beginPlacement(s.earningsRectNow) {
		return PlaceNoGame
	}
	s.syncGrip("earnings")
	s.emitTradeHistory(s.GetTradeHistory())
	return PlaceOK
}

// FinishEarningsPlace ends placing; with save, the overlay keeps the place
// it was dragged to.
func (s *TradeService) FinishEarningsPlace(save bool) {
	if !s.finishPlacement("earnings", save, false) {
		return
	}
	s.emitTradeHistory(s.GetTradeHistory())
	s.syncEarningsOverlay()
}

// earningsRectNow is the overlay's place in client for the current settings.
func (s *TradeService) earningsRectNow(client image.Rectangle) image.Rectangle {
	st := s.settings.Get()
	dpi := s.boxDPI()
	return s.box("earnings").rect(client, &st, dpi, earningsWidth, earningsHeight)
}

// syncEarningsOverlay shows the earnings over the game while it is the
// active window and the overlay is switched on, and hides it otherwise.
func (s *TradeService) syncEarningsOverlay() {
	s.syncBox("earnings", func() bool {
		_, on, _ := s.tradeHistoryOn()
		return on
	}, s.earningsRectNow)
}

// earningsRect places the overlay in a corner of the game's client area
// (physical pixels), clear of its edge, or where it was dragged (fx, fy:
// its top-left corner as a share of the area), kept inside the area.
func earningsRect(client image.Rectangle, corner string, fx, fy, dpi float64) image.Rectangle {
	return boxRect(client, corner, fx, fy, dpi, earningsWidth, earningsHeight)
}

func (s *TradeService) subscribeHistory(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.TradeHistory != next.TradeHistory || old.GameEdition != next.GameEdition || old.EarningsOverlay != next.EarningsOverlay || old.EarningsCorner != next.EarningsCorner || old.EarningsX != next.EarningsX || old.EarningsY != next.EarningsY {
			s.applyTradeHistory(old, next)
		}
	})
}

func (s *TradeService) trackerVisible() bool {
	return s.trackerWindow != nil && s.trackerWindow.IsVisible()
}
