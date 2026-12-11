package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"poe2filter/internal/gamesounds"
	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

// Live search: saved market searches the player starts from the market's
// Live Search tab. New listings raise a Windows notification and the chosen
// game sound; the market lists them with the usual hideout button.

type LiveSearchService struct {
	eventOutput
	dir             string
	settings        settingsAccess
	live            *trade.LiveManager
	overlayClient   *trade.Client
	overlaySearches *overlay.SearchStore
	overlayCatalog  *overlay.CatalogStore
	liveAlert       liveAlerts
	liveMu          sync.Mutex
	notify          func(string, string, string)
	tagListingStats func([]trade.EvaluatedListing)
	rememberSeller  func(string)
}

// liveAlerts keeps the sound from piling up when several searches fire at
// once.
type liveAlerts struct {
	mu        sync.Mutex
	lastSound time.Time
}

func newLiveManager(s *LiveSearchService) *trade.LiveManager {
	return trade.NewLiveManager(trade.LiveOptions{
		Client:   s.overlayClient,
		OnChange: s.liveChanged,
		OnFound:  s.liveFound,
		Describe: describeLiveError,
		Log:      s.liveLog,
	})
}

// liveLog appends to <data>\live.log what the live sockets do (connects,
// GGG's frames, fetch errors), so a search that finds nothing can be
// diagnosed. It never holds the session. The file restarts past 512 KB.
func (s *LiveSearchService) liveLog(msg string) {
	log.Print(msg)
	path := filepath.Join(s.dir, "live.log")
	s.liveAlert.mu.Lock()
	defer s.liveAlert.mu.Unlock()
	flag := os.O_APPEND | os.O_CREATE | os.O_WRONLY
	if fi, err := os.Stat(path); err == nil && fi.Size() > 512<<10 {
		flag = os.O_TRUNC | os.O_CREATE | os.O_WRONLY
	}
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\r\n", time.Now().Format("2006-01-02 15:04:05"), msg)
}

func describeLiveError(err error) string {
	var apiErr *trade.APIError
	var retry *trade.LiveRetry
	switch {
	case errors.As(err, &retry) && retry.Busy:
		return i18n.T("live.err.busy", shortDuration(retry.Wait))
	case errors.As(err, &retry):
		return i18n.T("live.err.dropped", shortDuration(retry.Wait))
	case errors.Is(err, trade.ErrNotSignedIn):
		return i18n.T("live.err.login")
	case errors.Is(err, trade.ErrLiveLimit):
		return i18n.T("live.err.limit", trade.MaxLiveSearches)
	case errors.Is(err, trade.ErrLiveAuth):
		return i18n.T("live.err.auth")
	case errors.As(err, &apiErr) && apiErr.Status == 429:
		return i18n.T("live.err.quota")
	case errors.As(err, &apiErr) && (apiErr.Status == 401 || apiErr.Status == 403):
		return i18n.T("live.err.auth")
	case errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500:
		return i18n.T("live.err.query")
	}
	return i18n.T("live.err.network", err)
}

// shortDuration writes a wait compactly: "30s", "2m", "1m30s".
func shortDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d >= time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return d.String()
}

func (s *LiveSearchService) liveChanged() {
	if s.eventsAvailable() {
		s.emit("live-state", s.live.States())
	}
}

func (s *LiveSearchService) liveFound(state trade.LiveState, listings []trade.EvaluatedListing) {
	if s.eventsAvailable() {
		s.emit("live-found", state)
	}
	settings := s.settings.Get()

	if settings.LiveNotify && s.notify != nil {
		first := listings[0]
		s.rememberSeller(first.HideoutToken)
		name := first.Item.Name
		if name == "" {
			name = first.Item.BaseType
		}
		price := s.formatPrice(first.Amount, first.Currency)
		body := i18n.T("live.notifyOne", name, price)
		if len(listings) > 1 {
			body = i18n.T("live.notifyMany", len(listings), name, price)
		}
		s.notify("live-"+state.ID, i18n.T("live.notifyTitle", state.Name), body)
	}
	if settings.LiveSound != "none" && gamesounds.Known(settings.LiveSound) {
		s.liveAlert.mu.Lock()
		due := time.Since(s.liveAlert.lastSound) > 2*time.Second
		if due {
			s.liveAlert.lastSound = time.Now()
		}
		s.liveAlert.mu.Unlock()
		if due {
			if path, err := gamesounds.Ensure(s.dir, settings.LiveSound); err == nil {
				_ = playSound(path, 0)
			}
		}
	}
}

// formatPrice names the currency the way the trade site does ("5 × Divine
// Orb"), falling back to GGG's id when the catalog is not loaded.
func (s *LiveSearchService) formatPrice(amount float64, currency string) string {
	name := s.overlayCatalog.CachedCurrencyName(currency)
	return fmt.Sprintf("%g × %s", amount, name)
}

// LiveSearches lists the live searches started in this session.
func (s *LiveSearchService) LiveSearches() []trade.LiveState {
	return s.live.States()
}

// StartLiveSearch opens a live search for a saved search.
func (s *LiveSearchService) StartLiveSearch(id string) ([]trade.LiveState, error) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	found, err := s.startSavedLocked(id)
	if err == nil {
		if found {
			s.rememberLive(id, true)
		} else {
			err = errors.New(i18n.T("live.err.missing"))
		}
	}
	return s.live.States(), err
}

func (s *LiveSearchService) startSavedLocked(id string) (found bool, err error) {
	library, err := s.overlaySearches.List()
	if err != nil {
		return false, err
	}
	for _, saved := range library.Searches {
		if saved.ID == id {
			if err := s.live.Start(saved.ID, saved.Name, saved.Query); err != nil {
				return true, errors.New(describeLiveError(err))
			}
			return true, nil
		}
	}
	return false, nil
}

func (s *LiveSearchService) StopLiveSearch(id string) []trade.LiveState {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	s.live.Stop(id)
	s.rememberLive(id, false)
	return s.live.States()
}

// ---- Remembered live searches -----------------------------------------------
// The searches the player started (and did not stop) are kept in
// live_searches.json and started again when the app starts; quitting the app
// stops them without forgetting them. Each restart costs one search.

type liveFile struct {
	IDs []string `json:"ids"`
}

func (s *LiveSearchService) livePath() string { return filepath.Join(s.dir, "live_searches.json") }

func (s *LiveSearchService) rememberedLive() []string {
	var f liveFile
	if raw, err := os.ReadFile(s.livePath()); err == nil {
		_ = json.Unmarshal(raw, &f)
	}
	return f.IDs
}

// The caller holds liveMu across the manager change and this file update.
func (s *LiveSearchService) rememberLive(id string, on bool) {
	ids := slices.DeleteFunc(s.rememberedLive(), func(x string) bool { return x == id })
	if on {
		ids = append(ids, id)
	}
	raw, err := json.Marshal(liveFile{IDs: ids})
	if err == nil {
		_ = prices.WriteFileAtomic(s.livePath(), raw)
	}
}

// restoreLiveSearches starts the remembered searches when the active Edition
// has a linked session. Otherwise the list is kept for later.
func (s *LiveSearchService) restoreLiveSearches(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(10 * time.Second): // let the session and catalog load
	}
	ids := s.rememberedLive()
	if len(ids) == 0 {
		return
	}
	if !s.overlayClient.SignedIn() {
		s.liveLog("restore: not signed in, remembered searches wait")
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		s.restoreLive(id)
	}
}

func (s *LiveSearchService) restoreLive(id string) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	if !slices.Contains(s.rememberedLive(), id) {
		return
	}
	found, err := s.startSavedLocked(id)
	if err != nil {
		s.liveLog(fmt.Sprintf("restore %s: %v", id, err))
	} else if !found {
		s.rememberLive(id, false)
	}
}

// LiveResults are a live search's found listings, newest first.
func (s *LiveSearchService) LiveResults(id string) []trade.EvaluatedListing {
	listings := s.live.Results(id)
	if len(listings) != 0 {
		// Results copies the listing structs. Give the view its own mod slices
		// before filling in stat IDs so it never edits the manager's snapshot.
		for i := range listings {
			listings[i].Item.Mods = slices.Clone(listings[i].Item.Mods)
		}
		s.tagListingStats(listings)
	}
	return listings
}

func (s *LiveSearchService) ClearLiveResults(id string) []trade.LiveState {
	s.live.Clear(id)
	return s.live.States()
}

// SetLiveAlerts changes how a live search announces a find, without touching
// the overlay's shortcuts.
func (s *LiveSearchService) SetLiveAlerts(sound string, notify bool) (overlay.Settings, error) {
	if sound != "none" && !gamesounds.Known(sound) {
		return s.settings.Get(), errors.New(i18n.T("err.soundInvalid"))
	}
	next, err := s.settings.Update(func(next *overlay.Settings) { next.LiveSound, next.LiveNotify = sound, notify })
	return next, err
}

func (s *AppService) liveLog(msg string) { s.liveSearch.liveLog(msg) }
