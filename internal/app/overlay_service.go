package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/edition"
	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

const overlayEvaluationCacheTTL = 10 * time.Minute

type overlayEvaluationCacheEntry struct {
	result    trade.Evaluation
	expiresAt time.Time
}

type overlayEvaluationFlight struct {
	done   chan struct{}
	result trade.Evaluation
	err    error
}

// DefaultChatCommands are the game command shortcuts a new install starts
// with, for the settings page's "restore defaults".
func (s *AppService) DefaultChatCommands() []overlay.ChatCommand {
	return overlay.DefaultChatCommands()
}

func (s *AppService) GetHotkeyTable() []overlay.HotkeySpec { return overlay.HotkeySettingsRows() }

func (s *AppService) GetOverlaySettings() overlay.Settings {
	return s.settings.Get()
}

// SaveOverlaySettings applies only the fields edited in the calling window.
// Nested objects merge into the latest snapshot, including trade whisper preferences.
func (s *AppService) SaveOverlaySettings(changes map[string]any) (overlay.Settings, error) {
	return s.settings.patch(changes)
}

func (s *AppService) GetTradeCatalog() (overlay.Catalog, error) {
	return s.overlayCatalog.Load(context.Background())
}

// TradeCurrencies lists the currencies listings are priced in, with icons,
// without sending the whole stat catalog to a window that only shows prices.
func (s *AppService) TradeCurrencies() ([]overlay.CurrencyEntry, error) {
	catalog, err := s.overlayCatalog.Load(context.Background())
	if err != nil {
		return nil, err
	}
	return catalog.Currencies, nil
}

// QuoteCurrency prices a stackable item from the filter's price snapshot.
func (s *AppService) QuoteCurrency(name string) overlay.CurrencyQuote {
	return overlay.QuoteCurrency(s.eng.Prices(), name)
}

// UniqueIcons maps unique names to their art, from the last price snapshot
// (poe.ninja sends an icon with each unique). An unidentified unique shows
// these so the player can tell the candidates apart by their look.
func (s *AppService) UniqueIcons() map[string]string {
	out := map[string]string{}
	snap := s.eng.Prices()
	if snap == nil {
		return out
	}
	for _, base := range snap.UniqueBases {
		for _, u := range base.Uniques {
			if u.Icon != "" && out[u.Name] == "" {
				out[u.Name] = u.Icon
			}
		}
	}
	return out
}

// StatTiers returns the modifier tier tables of a base, or of an item class
// when the search names only a category. An empty list means none are known
// (the tiers could not be built yet, or the item rolls no tiered stats).
func (s *AppService) StatTiers(baseType, itemClass string) ([]overlay.TierTable, error) {
	data, err := s.overlayTiers.Load(context.Background())
	if err != nil {
		return nil, err
	}
	return data.For(baseType, itemClass), nil
}

func (s *AppService) RefreshTradeCatalog() (overlay.Catalog, error) {
	return s.overlayCatalog.Refresh(context.Background())
}

func (s *AppService) GetOverlaySnapshot() overlay.Snapshot {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlaySnapshot
}

func (s *AppService) GetOverlayDraft() trade.EvaluateRequest {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlayDraft
}

func (s *AppService) GetSavedOverlaySearches() (overlay.SearchLibrary, error) {
	return s.overlaySearches.List()
}

func (s *AppService) SaveOverlaySearch(name, folder string, query trade.EvaluateRequest) (overlay.SearchLibrary, error) {
	return s.overlaySearches.Save(name, folder, query)
}

func (s *AppService) DeleteOverlaySearch(id string) (overlay.SearchLibrary, error) {
	s.liveSearch.liveMu.Lock()
	defer s.liveSearch.liveMu.Unlock()
	s.live.Forget(id)
	s.liveSearch.rememberLive(id, false)
	return s.overlaySearches.Delete(id)
}

// UpdateOverlaySearch saves an edited search over the saved one it was opened
// from. A live search running for it starts again with the new query; if it
// cannot, it shows as stopped in the live list and the save still stands.
func (s *AppService) UpdateOverlaySearch(id, name string, query trade.EvaluateRequest) (overlay.SearchLibrary, error) {
	s.liveSearch.liveMu.Lock()
	defer s.liveSearch.liveMu.Unlock()
	lib, err := s.overlaySearches.Update(id, name, query)
	if err != nil || !s.live.Running(id) {
		return lib, err
	}
	s.live.Stop(id)
	if err := s.live.Start(id, strings.TrimSpace(name), query); err != nil {
		s.liveLog("restart " + id + " after update: " + err.Error())
	}
	return lib, nil
}

func (s *AppService) RenameOverlaySearch(id, name string) (overlay.SearchLibrary, error) {
	lib, err := s.overlaySearches.Rename(id, name)
	if err == nil {
		s.live.Rename(id, strings.TrimSpace(name))
	}
	return lib, err
}

// MoveOverlaySearch puts a saved search into a folder ("" = top level).
func (s *AppService) MoveOverlaySearch(id, folder string) (overlay.SearchLibrary, error) {
	return s.overlaySearches.Move(id, folder)
}

func (s *AppService) CreateSearchFolder(name string) (overlay.SearchLibrary, error) {
	return s.overlaySearches.CreateFolder(name)
}

func (s *AppService) RenameSearchFolder(id, name string) (overlay.SearchLibrary, error) {
	return s.overlaySearches.RenameFolder(id, name)
}

// DeleteSearchFolder removes a folder and moves its searches to the top level.
func (s *AppService) DeleteSearchFolder(id string) (overlay.SearchLibrary, error) {
	return s.overlaySearches.DeleteFolder(id)
}

// ParseOverlayText is also useful for diagnostics: a copied item can be pasted
// into the expanded market without needing to synthesize game input.
func (s *AppService) ParseOverlayText(raw string) (overlay.Snapshot, error) {
	catalog, err := s.overlayCatalog.Load(context.Background())
	if err != nil {
		return overlay.Snapshot{}, err
	}
	item, err := overlay.ParseItemWith(raw, catalog, overlay.ParseOptions{SignedIn: s.overlayClient.SignedIn()})
	if err != nil {
		return overlay.Snapshot{}, err
	}
	snap := overlay.Snapshot{Item: &item}
	s.setOverlaySnapshot(snap)
	return snap, nil
}

// EvaluateOverlay reuses identical successful searches for ten minutes unless
// refresh is true. In-flight requests are shared as well, so opening Market
// while the compact overlay is evaluating cannot consume a second GGG search.
func (s *AppService) EvaluateOverlay(in trade.EvaluateRequest, refresh bool) (trade.Evaluation, error) {
	if in.League == "" {
		in.League = s.eng.Config().LeagueName
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return trade.Evaluation{}, err
	}
	key := s.overlayClient.Host() + string(encoded)
	now := time.Now()

	s.overlayEvalMu.Lock()
	for cachedKey, cached := range s.overlayEvalCache {
		if !cached.expiresAt.After(now) {
			delete(s.overlayEvalCache, cachedKey)
		}
	}
	if !refresh {
		if cached, ok := s.overlayEvalCache[key]; ok {
			s.overlayEvalMu.Unlock()
			return cached.result, nil
		}
	}
	if flight, ok := s.overlayEvalFlights[key]; ok {
		s.overlayEvalMu.Unlock()
		<-flight.done
		return flight.result, flight.err
	}
	flight := &overlayEvaluationFlight{done: make(chan struct{})}
	s.overlayEvalFlights[key] = flight
	s.overlayEvalMu.Unlock()

	result, evalErr := s.evaluateOverlayFresh(in)
	s.overlayEvalMu.Lock()
	flight.result, flight.err = result, evalErr
	if evalErr == nil {
		s.overlayEvalCache[key] = overlayEvaluationCacheEntry{result: result, expiresAt: time.Now().Add(overlayEvaluationCacheTTL)}
	}
	delete(s.overlayEvalFlights, key)
	close(flight.done)
	s.overlayEvalMu.Unlock()
	return result, evalErr
}

func (s *AppService) evaluateOverlayFresh(in trade.EvaluateRequest) (trade.Evaluation, error) {
	if wait := s.overlayClient.Search.NextIn(); wait > 5*time.Second {
		return trade.Evaluation{}, errors.New(quotaWaitMessage(s.overlayClient.Search.Status()))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := s.overlayClient.Evaluate(ctx, in)
	if err == nil {
		s.rememberSearchLang(result.SearchID, in.Lang)
		s.tagListingStats(result.Listings)
		result.SignedIn = s.overlayClient.SignedIn()
		return result, nil
	}
	var apiErr *trade.APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Status == 429:
		return trade.Evaluation{}, errors.New(quotaPenaltyMessage(s.overlayClient.Search.Status()))
	case errors.As(err, &apiErr) && apiErr.Blocked():
		return trade.Evaluation{}, errors.New(i18n.T("overlay.err.blocked"))
	case strings.Contains(strings.ToLower(err.Error()), "content exceeded"):
		return trade.Evaluation{}, errors.New(i18n.T("overlay.err.tooBroad"))
	case strings.Contains(strings.ToLower(err.Error()), "query is too complex"):
		// Measured: without a login GGG refuses any Weighted Sum group, even
		// one with a single stat, while And and Count groups pass.
		if hasWeightGroup(in) && !s.overlayClient.SignedIn() {
			return trade.Evaluation{}, errors.New(i18n.T("overlay.err.weightNeedsLogin"))
		}
		if s.overlayClient.SignedIn() {
			// GGG adds this hint only for requests it did not count as signed in.
			if strings.Contains(strings.ToLower(err.Error()), "logging in will increase") {
				return trade.Evaluation{}, errors.New(i18n.T("overlay.err.sessionIgnored"))
			}
			return trade.Evaluation{}, errors.New(i18n.T("overlay.err.tooComplex"))
		}
		return trade.Evaluation{}, errors.New(i18n.T("overlay.err.tooComplexSignedOut"))
	case errors.Is(err, context.DeadlineExceeded):
		return trade.Evaluation{}, errors.New(i18n.T("overlay.err.searchTimeout"))
	default:
		return trade.Evaluation{}, err
	}
}

// FetchOverlayListings loads the next page of a search the overlay already
// ran. It uses fetch quota only, so the result list can grow as it scrolls.
func (s *AppService) FetchOverlayListings(searchID string, ids []string) ([]trade.EvaluatedListing, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	listings, err := s.overlayClient.FetchEvaluatedIn(ctx, s.searchLang(searchID), searchID, ids)
	var apiErr *trade.APIError
	switch {
	case err == nil:
		s.tagListingStats(listings)
		return listings, nil
	case errors.As(err, &apiErr) && apiErr.Status == 429:
		return nil, errors.New(i18n.T("overlay.err.fetchLimit"))
	case errors.As(err, &apiErr) && apiErr.Blocked():
		return nil, errors.New(i18n.T("overlay.err.blocked"))
	case errors.Is(err, context.DeadlineExceeded):
		return nil, errors.New(i18n.T("overlay.err.fetchTimeout"))
	default:
		return nil, err
	}
}

// tagListingStats gives every listing mod line its trade stat, so Market can
// sort by any affix it shows. GGG names the stat of each line itself; the
// catalog wording is the fallback for a line that came without one.
func (s *AppService) tagListingStats(listings []trade.EvaluatedListing) {
	catalog, err := s.overlayCatalog.Load(context.Background())
	if err != nil {
		return
	}
	tagListingStats(listings, catalog)
}

func tagListingStats(listings []trade.EvaluatedListing, catalog overlay.Catalog) {
	for li := range listings {
		item := &listings[li].Item
		for mi := range item.Mods {
			mod := &item.Mods[mi]
			if mod.StatID != "" {
				continue
			}
			kind := mod.Type
			if kind == "fractured" || kind == "desecrated" {
				kind = "explicit"
			}
			mod.StatID = overlay.ListingStatID(mod.Description, kind, item.StatHashes, catalog)
		}
	}
}

// RememberSeller records a listing only after its result has been accepted for display.
func (s *AppService) RememberSeller(token string) {
	if token == "" {
		return
	}
	s.overlayMu.Lock()
	s.recentSeller = token
	s.overlayMu.Unlock()
}

func (s *AppService) travelToRecentSeller() {
	s.overlayMu.RLock()
	token := s.recentSeller
	s.overlayMu.RUnlock()
	message := i18n.T("hk.noSeller")
	if token != "" {
		err := s.TravelToHideout(token)
		if err == nil {
			return
		}
		message = err.Error()
	}
	if s.notify != nil {
		s.notify("recent-seller", "OpenPoE2 Overlay KR", message)
	}
}

// TravelToHideout takes the player to the seller's hideout for an instant
// buyout listing (needs the pathofexile.com session and the game running on
// the same account).
func (s *AppService) TravelToHideout(token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := s.overlayClient.TravelToHideout(ctx, token)
	var apiErr *trade.APIError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, trade.ErrNotSignedIn):
		return errors.New(i18n.T("overlay.err.hideoutNeedsLogin"))
	case errors.Is(err, trade.ErrHideoutDenied):
		return errors.New(i18n.T("overlay.err.hideoutDenied"))
	case errors.As(err, &apiErr) && (apiErr.Status == 401 || apiErr.Status == 403):
		return errors.New(i18n.T("overlay.err.hideoutSession"))
	case errors.As(err, &apiErr) && apiErr.Status == 429:
		return errors.New(i18n.T("overlay.err.hideoutLimit"))
	default:
		return err
	}
}

// OverlayQuota reports how full GGG's search windows are for this IP, so the
// overlay can show who is spending the quota and why a search waits.
func (s *AppService) OverlayQuota() trade.QuotaStatus {
	return s.overlayClient.Search.Status()
}

func quotaWaitMessage(st trade.QuotaStatus) string {
	wait := formatWait(st.WaitSec)
	switch st.WaitReason {
	case trade.WaitPenalty:
		return quotaPenaltyMessage(st)
	case trade.WaitShared:
		w := quotaWindow(st, st.WaitWindowSec)
		return i18n.T("overlay.quota.shared", windowLabel(st.WaitWindowSec), w.Hits, w.Limit, wait)
	case trade.WaitOurs:
		w := quotaWindow(st, st.WaitWindowSec)
		return i18n.T("overlay.quota.ours", windowLabel(st.WaitWindowSec), w.Allowed, w.Limit, wait)
	}
	return i18n.T("overlay.quota.wait", wait)
}

func quotaPenaltyMessage(st trade.QuotaStatus) string {
	wait := formatWait(int(time.Until(st.RestrictedUntil).Seconds() + 0.999))
	if st.RestrictedWindowSec > 0 {
		w := quotaWindow(st, st.RestrictedWindowSec)
		return i18n.T("overlay.quota.penaltyWindow", windowLabel(st.RestrictedWindowSec), w.Limit, wait)
	}
	return i18n.T("overlay.quota.penalty", wait)
}

func quotaWindow(st trade.QuotaStatus, periodSec int) trade.QuotaWindow {
	for _, w := range st.Windows {
		if w.PeriodSec == periodSec {
			return w
		}
	}
	return trade.QuotaWindow{PeriodSec: periodSec}
}

func windowLabel(sec int) string {
	switch {
	case sec >= 3600 && sec%3600 == 0:
		return i18n.T("overlay.window.hours", sec/3600)
	case sec >= 60 && sec%60 == 0:
		return i18n.T("overlay.window.minutes", sec/60)
	default:
		return i18n.T("overlay.window.seconds", sec)
	}
}

func formatWait(sec int) string {
	switch {
	case sec <= 0:
		return i18n.T("overlay.wait.soon")
	case sec < 60:
		return i18n.T("overlay.wait.sec", sec)
	case sec < 3600:
		if sec%60 == 0 {
			return i18n.T("overlay.wait.min", sec/60)
		}
		return i18n.T("overlay.wait.minSec", sec/60, sec%60)
	default:
		return i18n.T("overlay.wait.hourMin", sec/3600, sec%3600/60)
	}
}

func (s *AppService) HideOverlay() {
	if s.overlayWindow != nil {
		s.overlayWindow.Hide()
	}
}

func (s *AppService) HideMarket() {
	if s.marketWindow != nil {
		s.marketWindow.Hide()
	}
}

func (s *AppService) ShowMarket() {
	if s.marketWindow == nil {
		return
	}
	s.marketWindow.EmitEvent("overlay-query", s.GetOverlayDraft())
	s.showMarketWindow()
}

func (s *AppService) ShowMarketWithQuery(in trade.EvaluateRequest) {
	s.overlayMu.Lock()
	s.overlayDraft = in
	s.marketSnapshot = nil
	s.overlayMu.Unlock()
	if s.marketWindow == nil {
		return
	}
	s.marketWindow.EmitEvent("overlay-query", in)
	s.showMarketWindow()
}

// PreviewOverlay opens the compact window without touching the clipboard. It
// lets users verify placement and scale from Settings; the latest item remains
// visible when one has already been captured.
func (s *AppService) PreviewOverlay() {
	snap := s.GetOverlaySnapshot()
	if snap.Item == nil && snap.Error == "" {
		snap.Error = i18n.T("overlay.hover")
	}
	s.showOverlaySnapshot(snap)
}

func (s *AppService) OpenTradePage(rawURL string) error {
	if !edition.IsSearchURL(rawURL) {
		return errors.New("invalid Path of Exile trade URL")
	}
	// Korean players read the same search on the Korean trade site.
	return s.app.Browser.OpenURL(s.overlayClient.Edition().SiteURL(rawURL))
}

type priceEvent int

const (
	priceBlur priceEvent = iota
	priceMovement
	priceShortcut
)

func shouldClosePrice(mode string, event priceEvent) bool {
	switch event {
	case priceBlur:
		return mode == overlay.CloseOnClick
	case priceMovement:
		return mode == overlay.CloseOnMovement
	case priceShortcut:
		return mode == overlay.CloseManually
	}
	return false
}

func (s *AppService) priceCloseMode() string {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	if s.asking {
		return overlay.CloseOnClick
	}
	return s.closeModeFor(s.overlaySnapshot.Mode)
}

// closeModeFor is how a window opened in mode closes: the player's choice is
// for prices, the others are answered or clicked away.
func (s *AppService) closeModeFor(mode string) string {
	if mode != "" {
		return overlay.CloseOnClick
	}
	return s.settings.Get().CloseMode
}

func (s *AppService) syncPriceInput() {
	if s.overlayWindow == nil {
		return
	}
	// The mode is read here and not on the UI thread, where nothing may wait
	// for overlayMu: rebinding the shortcuts holds it and waits for that thread.
	// Instead it is applied again when it changed meanwhile.
	for mode := s.priceCloseMode(); ; {
		application.InvokeSync(func() {
			w := s.overlayWindow
			visible := w.IsVisible()
			hwnd := uintptr(w.NativeWindow())
			overlay.SetPassivePrice(hwnd, visible && mode != overlay.CloseOnClick)
			if err := overlay.WatchMovement(hwnd, visible && shouldClosePrice(mode, priceMovement)); err != nil {
				log.Printf("movement shortcut: %v", err)
			}
		})
		now := s.priceCloseMode()
		if now == mode {
			return
		}
		mode = now
	}
}

func (s *AppService) captureOverlay() {
	if s.overlayWindow != nil && s.overlayWindow.IsVisible() && shouldClosePrice(s.priceCloseMode(), priceShortcut) {
		s.HideOverlay()
		return
	}
	s.captureItem("")
}

// captureHide reads the item like the price check, for the hide window.
func (s *AppService) captureHide() { s.captureItem("hide") }

// captureItem copies the item under the cursor from the game and shows it
// in the compact window, priced (mode "") or to hide (mode "hide").
func (s *AppService) captureItem(mode string) {
	enabled := s.settings.Get().Enabled
	if !enabled {
		return
	}
	// A second press while the first is still being read adds no copy of its own.
	if !s.copying.TryLock() {
		return
	}
	asked := s.captures.Add(1)
	target := overlay.AimAtGame()
	switched, ok, raw := s.copyFromGame(target)
	if !ok {
		// Nothing is copied into whatever window is in front instead. It is
		// told where the shortcut was pressed, and nowhere else.
		log.Printf("overlay: the game did not take the focus (moved to it: %t)", switched)
		s.showAsked(asked, overlay.ForegroundWindow() != target.From, overlay.Snapshot{Error: i18n.T("overlay.noCopy"), Mode: mode})
		return
	}
	// Reading the item can take a while: a list to download, the screen.
	wanted := func() bool { return !s.comesTooLate(asked, mode, inAnotherProgram(overlay.ForegroundWindow())) }
	show := func(snap overlay.Snapshot) { s.showAsked(asked, true, snap) }
	catalog, err := s.overlayCatalog.Load(context.Background())
	opts := overlay.ParseOptions{SignedIn: s.overlayClient.SignedIn()}
	shown := ""
	if raw == "" {
		// The game copies nothing for a gem socketed in the Skills panel or an
		// Expedition reward, and may miss a copy; the tooltip is then read off
		// the screen instead of pressing the keys again.
		text, ok := "", false
		if err == nil && wanted() {
			text, shown, ok = s.itemFromScreen(catalog, target.Game)
		}
		if !ok {
			log.Printf("overlay: the game copied no item (focus moved to it: %t)", switched)
			show(overlay.Snapshot{Error: i18n.T("overlay.noCopy"), Mode: mode})
			return
		}
		log.Print("overlay: the game copied no item, its name was read off the screen")
		raw = text
	}
	if err != nil {
		show(overlay.Snapshot{Error: i18n.T("overlay.catalogFailed", err), Mode: mode})
		return
	}
	item, err := overlay.ParseItemWith(raw, catalog, opts)
	if err != nil {
		// Whatever the parser tripped on, the copy was not a game item.
		show(overlay.Snapshot{Error: i18n.T("overlay.notAnItem"), Mode: mode})
		return
	}
	if mode == "db" {
		if !wanted() {
			return
		}
		if err := s.openItemDB(item); err != nil {
			show(overlay.Snapshot{Error: err.Error()})
		}
		return
	}
	if shown != "" {
		// Read off the screen in the game's language: shown as the game
		// writes it.
		if item.Name != "" {
			item.DisplayName = shown
		} else {
			item.DisplayBase = shown
		}
	}
	show(overlay.Snapshot{Item: &item, Mode: mode})
}

// copyFromGame gives the game the focus and copies the hovered item from it
// (overlay.CopyHoveredItem). The shortcut is global, so it also fires while
// our own window has focus; the copy keys go to the focused window and must
// reach the game instead. The caller holds copying, which is let go here.
func (s *AppService) copyFromGame(target overlay.GameTarget) (switched, ok bool, raw string) {
	defer s.copying.Unlock()
	if switched, ok = target.Focus(); ok {
		raw = overlay.CopyHoveredItem(target.Game, switched)
	}
	return switched, ok, raw
}

// itemFromScreen reads the item under the cursor with Windows' text
// recognizer, a gem tooltip or an Expedition reward row, and returns it as
// copied item text, with the name as the game showed it when that was
// not English.
func (s *AppService) itemFromScreen(catalog overlay.Catalog, game uintptr) (text, shown string, ok bool) {
	var gems, currencies []string
	for _, group := range catalog.Items {
		for _, entry := range group.Entries {
			switch group.ID {
			case "gem":
				gems = append(gems, entry.Type)
			case "currency":
				currencies = append(currencies, entry.Type)
			}
		}
	}
	if len(gems) == 0 && len(currencies) == 0 {
		return "", "", false
	}
	loc := s.screenLocale()
	lines, x, y, err := overlay.ReadGameText(game)
	if err != nil {
		log.Printf("overlay: screen text: %v", err)
		return "", "", false
	}
	if loc != nil {
		// The game shows its own language's names, or the English ones
		// while Alt is held (the hotkey's Alt may still be down); the item
		// text gets the English one, like a copied item after translation.
		text, ok = overlay.ScreenItemTextIn(lines, float64(x), float64(y), append(loc.GemNames(), gems...),
			append(loc.NamesFor(currencies), currencies...), loc.ScreenWords())
		if ok {
			text, shown = englishScreenItem(loc, text)
		}
		return text, shown, ok
	}
	text, ok = overlay.ScreenItemText(lines, float64(x), float64(y), gems, currencies)
	return text, "", ok
}

func (s *AppService) setOverlaySnapshot(snap overlay.Snapshot) {
	s.rememberItem(snap.Item)
	overlay.MarkPriced(snap.Item, s.eng.Prices())
	s.overlayMu.Lock()
	s.overlaySnapshot = snap
	s.asking = false
	s.overlayDraft = trade.EvaluateRequest{}
	s.overlayMu.Unlock()
}

func (s *AppService) showOverlaySnapshot(snap overlay.Snapshot) {
	s.showAsked(s.captures.Add(1), false, snap)
}

// showAsked shows what request number asked of captures came to, unless the
// window has been asked for something else since. That is settled while
// showing is held: a newer request waits for it and is shown after this one.
// captured is for what was read in the game, not shown once the player has
// gone on to another program (comesTooLate).
func (s *AppService) showAsked(asked int64, captured bool, snap overlay.Snapshot) {
	s.showing.Lock()
	defer s.showing.Unlock()
	tooLate := func() bool {
		return s.comesTooLate(asked, snap.Mode, captured && inAnotherProgram(overlay.ForegroundWindow()))
	}
	if tooLate() {
		return // before an alert sounds for it
	}
	if snap.Item != nil && (snap.Mode == "" || snap.Mode == "info") {
		snap.Alerts = s.matchItemAlerts(*snap.Item) // may read the rules first
	}
	if tooLate() {
		return
	}
	// From here on it is the item shown; placing the window takes a few
	// milliseconds, and watchGameFocus closes it should the player leave.
	s.setOverlaySnapshot(snap)
	if s.overlayWindow == nil {
		return
	}
	s.confineWindows()
	// An exchange item shows only its worth card, so the window opens short
	// (the page then fits it to the card with FitOverlay).
	height := overlayHeight
	switch {
	case snap.Mode == "hide" || snap.Mode == "quick":
		height = overlayHideHeight
	case snap.Mode == "info":
		height = overlayInfoHeight
	case isExchange(snap):
		height = overlayExchangeHeight
	}
	s.overlayMu.Lock()
	s.overlayHeight = height
	s.overlayMu.Unlock()
	mode := s.priceCloseMode()
	quiet := opensQuietly(mode, snap.Mode, overlay.IsGameWindow(overlay.ForegroundWindow()))
	shown := s.quiet.shown.Add(1)
	if quiet {
		s.quiet.watched.Store(shown)
	}
	application.InvokeSync(func() { overlay.SetPassivePrice(uintptr(s.overlayWindow.NativeWindow()), mode != overlay.CloseOnClick) })
	s.applyOverlayScale()
	s.positionOverlayWindow(s.overlayWindow)
	s.overlayWindow.EmitEvent("overlay-item", snap)
	application.InvokeSync(func() {
		switch {
		case mode != overlay.CloseOnClick:
			overlay.ShowPriceInactive(uintptr(s.overlayWindow.NativeWindow()))
		case quiet:
			overlay.ShowQuietly(uintptr(s.overlayWindow.NativeWindow()))
		}
		s.overlayWindow.Show()
		if mode == overlay.CloseOnClick && !quiet && !(captured && inAnotherProgram(overlay.ForegroundWindow())) {
			s.overlayWindow.Focus()
		}
	})
	s.syncPriceInput()
	if s.priceCloseMode() != mode {
		s.HideOverlay() // another way of closing was chosen meanwhile
		return
	}
	if quiet {
		go s.closeQuietOverlay(shown)
	}
}

// anchorScreen is the monitor the game runs on, or the cursor's monitor when
// the game is not running.
func (s *AppService) anchorScreen() *application.Screen {
	x, y, ok := overlay.GameCenter()
	if !ok {
		x, y, ok = overlay.CursorPosition()
	}
	if ok {
		if screen := s.app.Screen.ScreenNearestPhysicalPoint(application.Point{X: x, Y: y}); screen != nil {
			return screen
		}
	}
	return s.app.Screen.GetPrimary()
}

func (s *AppService) positionOverlayWindow(window application.Window) {
	if screen := s.anchorScreen(); screen != nil {
		window.SetScreen(screen)
	}
	// PlaceInGame centres it. Wails' own Center would also make the window
	// the active one, hidden or not, and take the keyboard from the game.
	overlay.PlaceInGame(uintptr(window.NativeWindow()), true)
}

// confineWindows keeps the overlay and market inside the game window while
// they are dragged. The window procedure must be replaced on the UI thread.
func (s *AppService) confineWindows() {
	s.confineOnce.Do(func() {
		application.InvokeSync(func() {
			s.confineLabels()
			for _, w := range []application.Window{s.overlayWindow, s.marketWindow, s.craftWindow} {
				if w != nil {
					overlay.Confine(uintptr(w.NativeWindow()))
				}
			}
		})
	})
}

// watchGameFocus hides the overlay windows when the user switches from the
// game to another application. The manually closed price check stays open.
func (s *AppService) watchGameFocus() {
	own := uint32(os.Getpid())
	var last uintptr
	for range time.Tick(250 * time.Millisecond) {
		fg := overlay.ForegroundWindow()
		if fg == last || fg == 0 {
			continue
		}
		last = fg
		game := overlay.IsGameWindow(fg)
		s.setGameActive(game, fg)
		if game || overlay.WindowPID(fg) == own {
			continue
		}
		if overlay.ForegroundWindow() != fg {
			continue // back already; the next look settles it
		}
		s.hideExpedition() // may wait for a read to end
		if overlay.ForegroundWindow() != fg {
			continue
		}
		for _, w := range []application.Window{s.overlayWindow, s.marketWindow, s.craftWindow} {
			if w == s.overlayWindow && s.priceCloseMode() == overlay.CloseManually {
				continue
			}
			if w != nil && w.IsVisible() {
				w.Hide()
			}
		}
	}
}

// showMarketWindow makes the expanded market a monitor-sized workspace rather
// than a scaled modal. UI scale still controls the contents, but must never
// make the window itself spill outside (or occupy only part of) the monitor.
// toggleMarketFromHotkey opens the market window as it was left (a second
// press hides it), without reading an item from the game.
func (s *AppService) toggleMarketFromHotkey() {
	if s.marketWindow == nil {
		return
	}
	if s.marketWindow.IsVisible() && s.marketWindow.IsFocused() {
		s.marketWindow.Hide()
		return
	}
	s.showMarketWindow()
}

func (s *AppService) showMarketWindow() {
	if s.marketWindow == nil {
		return
	}

	s.confineWindows()
	screen := s.anchorScreen()
	if screen != nil {
		settings := s.settings.Get()
		s.marketWindow.UnMaximise()
		s.marketWindow.SetScreen(screen)
		area := s.windowArea()
		bounds := screen.WorkArea
		bounds.Width = marketWidthFor(settings, area, screen.WorkArea.Width)
		s.marketWindow.SetBounds(bounds)
		s.setWindowZoom(s.marketWindow, marketScaleFor(settings, area))
		overlay.PlaceInGame(uintptr(s.marketWindow.NativeWindow()), false)
	} else {
		s.marketWindow.Maximise()
	}

	s.marketWindow.Show()
	s.marketWindow.Focus()
}

// windowArea is the room the overlay windows have, in window (DIP) pixels:
// the game's client area on its screen, or the screen's work area when the
// game is not running. physicalHeight is the height the game draws at, which
// its own interface scales with. dpi is the Windows display scale every page
// is drawn at.
type windowArea struct {
	width, height  float64
	physicalHeight int
	dpi            float64
}

func areaOf(screen *application.Screen, gameW, gameH int, haveGame bool) windowArea {
	if screen == nil {
		return windowArea{}
	}
	dpi := float64(screen.ScaleFactor)
	if dpi <= 0 {
		dpi = 1
	}
	a := windowArea{width: float64(screen.WorkArea.Width), height: float64(screen.WorkArea.Height), physicalHeight: screen.PhysicalBounds.Height, dpi: dpi}
	if haveGame && gameW > 0 && gameH > 0 {
		a.width = min(a.width, float64(gameW)/dpi)
		a.height = min(a.height, float64(gameH)/dpi)
		a.physicalHeight = gameH
	}
	return a
}

// windowArea measures the room on the game's screen now.
func (s *AppService) windowArea() windowArea {
	if s.app == nil {
		return windowArea{}
	}
	w, h, ok := overlay.GameSize()
	return areaOf(s.anchorScreen(), w, h, ok)
}

// autoScale enlarges the windows when the game runs tall (2K, 4K), where its
// own interface grows with the resolution. Windows then draws the page at its
// display scale, which the game's interface ignores, so a screen kept at a low
// scale (common on ultrawide and 4K monitors) also gets the game's height in
// window pixels: the text keeps the size it has next to the game's interface
// on a 4K screen at 150%. It never drops below the fixed steps.
func autoScale(settings overlay.Settings, a windowArea) float64 {
	if !settings.AutoScale {
		return 1
	}
	step := 1.0
	switch {
	case a.physicalHeight >= 2000:
		step = 1.25
	case a.physicalHeight >= 1400:
		step = 1.10
	}
	if a.dpi <= 0 {
		return step
	}
	return max(step, float64(a.physicalHeight)/a.dpi/autoScaleHeight)
}

// autoScaleHeight is the game height in window pixels that gets scale 1:
// a 4K game at 150% (1440 window pixels) gets 1.25.
const autoScaleHeight = 2160 / 1.5 / 1.25

// fitScale is how far a page designed at w×h pixels must shrink to take at
// most share of the area (1 when it already fits). A 1080p game with Windows
// scaling leaves only ~830 pixels of height.
func fitScale(a windowArea, w, h, share float64) float64 {
	if a.width <= 0 || a.height <= 0 {
		return 1
	}
	return min(1, a.width*share/w, a.height*share/h)
}

func clampScale(v, lo, hi float64) float64 {
	return min(max(v, lo), hi)
}

// The UI size setting applies to every in-game window (price check, market,
// craft). The automatic part follows the game's size and shrinks a window
// that would not fit; the personal scale then enlarges or shrinks it. A
// window larger than the game is cut to it and its page scrolls, but the
// page is never zoomed wider than the game, so nothing is cut off sideways.

// widthRoom is the largest zoom at which a page w pixels wide still fits the
// area's width (no limit when the area is unknown).
func widthRoom(a windowArea, w, share float64) float64 {
	if a.width <= 0 {
		return 2
	}
	return a.width * share / w
}

func overlayScaleFor(settings overlay.Settings, a windowArea) float64 {
	auto := autoScale(settings, a)
	if settings.AutoScale {
		auto = min(auto, fitScale(a, overlayWidth, overlayHeight, 0.85))
	}
	scale := float64(settings.UIScale) / 100 * auto
	return clampScale(min(scale, widthRoom(a, overlayWidth, 0.95)), 0.5, 2.0)
}

// overlayWindowHeight is the window height for a page of h pixels at scale,
// cut to 95% of the area's height (the page scrolls inside).
func overlayWindowHeight(a windowArea, h int, scale float64) int {
	px := float64(h) * scale
	if a.height > 0 {
		px = min(px, a.height*0.95)
	}
	return int(px)
}

// The market fills a third of the screen's width; only its contents scale.
// Its largest zoom is set for a 150% screen and grows on lower Windows
// scales, so the cap is the same size on screen.
func marketScaleFor(settings overlay.Settings, a windowArea) float64 {
	scale := clampScale(float64(settings.UIScale)/100*autoScale(settings, a), 0.5, 2.0) * 0.82
	limit := 1.45
	if a.dpi > 0 {
		limit = max(limit, 1.45*1.5/a.dpi)
	}
	return clampScale(scale, 0.5, limit)
}

// marketMinWidth is the narrowest page (in page pixels) on which the
// market's three columns still fit: saved searches, search, filters.
const marketMinWidth = 720

// marketWidthFor is the market window's width. At the default UI size it
// takes a third of the screen; a larger UI size widens it by the same
// factor as its contents grow, so the page keeps the room it was laid out
// for instead of squeezing its columns into one another. It never gets
// wider than the screen or the game.
func marketWidthFor(settings overlay.Settings, a windowArea, workWidth int) int {
	third := float64(max(560, workWidth/3))
	normal := settings
	normal.UIScale = 100
	scale := marketScaleFor(settings, a)
	width := max(third*scale/marketScaleFor(normal, a), marketMinWidth*scale)
	limit := float64(workWidth)
	if a.width > 0 {
		limit = min(limit, a.width)
	}
	return int(min(width, limit))
}

// craftScaleFor keeps the craft page at its full two-column width: a window
// squeezed into a small game would otherwise stack the columns. Its height
// may run past the game; the columns scroll.
func craftScaleFor(settings overlay.Settings, a windowArea) float64 {
	auto := 1.0
	if settings.AutoScale {
		auto = fitScale(a, craftWidth, craftHeight, 1)
	}
	scale := float64(settings.UIScale) / 100 * auto
	return clampScale(min(scale, widthRoom(a, craftWidth, 1)), 0.5, 1.75)
}

// The compact overlay's size in page pixels (before UI scale). An exchange
// item's worth card needs far less height than a search. A search opens at
// overlayHeight and grows up to overlaySearchMaxHeight when the item's mods
// and the first listings need more room; the screen cuts it shorter.
const (
	overlayWidth           = 520
	overlayHeight          = 760
	overlaySearchMaxHeight = 1600
	overlayExchangeHeight  = 230
	overlayHideHeight      = 360
	// overlayInfoHeight is the item info card's first height; the page then
	// fits the window to it (FitOverlay).
	overlayInfoHeight = 480
)

func isExchange(snap overlay.Snapshot) bool {
	return snap.Item != nil && snap.Item.Exchange != ""
}

// The craft window's size in page pixels at scale 1.
const (
	craftWidth  = 1120
	craftHeight = 900
)

func (s *AppService) currentOverlayHeight() int {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	if s.overlayHeight <= 0 {
		return overlayHeight
	}
	return s.overlayHeight
}

// FitOverlay sets the compact overlay's height to the page's content (in page
// pixels). A worth card or the hide panel fits within the normal height; a
// search never gets shorter than it, only taller. The window keeps its top
// edge unless it would run past the game's bottom.
func (s *AppService) FitOverlay(height int) {
	s.overlayMu.Lock()
	if snap := s.overlaySnapshot; snap.Mode != "quick" && snap.Mode != "hide" && snap.Mode != "info" && !isExchange(snap) {
		height = min(max(height, overlayHeight), overlaySearchMaxHeight)
	} else {
		height = min(max(height, 120), overlayHeight)
	}
	changed := s.overlayHeight != height
	s.overlayHeight = height
	s.overlayMu.Unlock()
	if changed {
		s.applyOverlayScale()
	}
}

func (s *AppService) applyMainScale(percent int) {
	scale := float64(percent) / 100
	s.setWindowZoom(s.panel, scale)
	s.setWindowZoom(s.settingsWindow, scale)
}

func (s *AppService) applyOverlayScale() {
	settings := s.settings.Get()
	area := s.windowArea()
	scale := overlayScaleFor(settings, area)
	if s.overlayWindow != nil {
		s.overlayWindow.SetSize(int(overlayWidth*scale), overlayWindowHeight(area, s.currentOverlayHeight(), scale))
		overlay.PlaceInGame(uintptr(s.overlayWindow.NativeWindow()), false)
		s.setWindowZoom(s.overlayWindow, scale)
	}
	if s.marketWindow != nil {
		// A larger UI size widens the window with its contents.
		if screen := s.anchorScreen(); screen != nil && s.marketWindow.IsVisible() {
			b := s.marketWindow.Bounds()
			if w := marketWidthFor(settings, area, screen.WorkArea.Width); w != b.Width {
				b.Width = w
				s.marketWindow.SetBounds(b)
			}
		}
		s.setWindowZoom(s.marketWindow, marketScaleFor(settings, area))
	}
	if s.craftWindow != nil {
		s.setWindowZoom(s.craftWindow, craftScaleFor(settings, area))
	}
}

// setWindowZoom scales a window's page. WebView2's zoom, as Wails sets it,
// never goes below 1 (smaller values silently become 1), so the part under
// 1 is applied by the page itself as CSS zoom; see UIZoom.
func (s *AppService) setWindowZoom(w application.Window, scale float64) {
	if w == nil {
		return
	}
	w.SetZoom(max(scale, 1))
	css := min(scale, 1)
	s.zoomMu.Lock()
	if s.pageZoom == nil {
		s.pageZoom = map[string]float64{}
	}
	s.pageZoom[w.Name()] = css
	s.zoomMu.Unlock()
	// Events reach every window, so each page picks its own by name.
	w.EmitEvent("ui-zoom", map[string]any{"window": w.Name(), "zoom": css})
}

// UIZoom is the CSS zoom a window's page applies to itself (1 = none), for a
// page that loads after the window was sized.
func (s *AppService) UIZoom(window string) float64 {
	s.zoomMu.Lock()
	defer s.zoomMu.Unlock()
	if z, ok := s.pageZoom[window]; ok && z > 0 {
		return z
	}
	return 1
}

func hasWeightGroup(in trade.EvaluateRequest) bool {
	for _, group := range in.Groups {
		if kind := strings.ToLower(group.Type); kind == "weight" || kind == "weight2" {
			return true
		}
	}
	return false
}

func (s *AppService) subscribeWindows(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.ExpeditionManualOnly != next.ExpeditionManualOnly || old.Enabled && !next.Enabled {
			go s.closeExpedition(s.GetExpeditionView().Seq, overlay.PanelDismissal{})
		}
		if old.MainScale != next.MainScale {
			s.applyMainScale(next.MainScale)
		}
		if old.UIScale != next.UIScale || old.AutoScale != next.AutoScale {
			s.applyOverlayScale()
		}
		if old.CloseMode != next.CloseMode && s.overlayWindow != nil {
			// An open price window was shown for the old way of closing.
			s.showing.Lock()
			s.HideOverlay()
			s.syncPriceInput()
			s.showing.Unlock()
		}
	})
}
