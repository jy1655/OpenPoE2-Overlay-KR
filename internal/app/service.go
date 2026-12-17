package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/edition"
	"poe2filter/internal/engine"

	"poe2filter/internal/filter"
	"poe2filter/internal/gamedata"
	"poe2filter/internal/i18n"
	"poe2filter/internal/insights"

	"poe2filter/internal/notices"
	"poe2filter/internal/overlay"

	"poe2filter/internal/profileclient"
	"poe2filter/internal/session"

	"poe2filter/internal/trade"
	"poe2filter/internal/uitheme"
)

// LanguageOption is one entry of the language picker.
type LanguageOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Auto marks the entry that follows the Windows display language. Label is
	// the language that choice currently resolves to, Resolved its code.
	Auto     bool   `json:"auto"`
	Resolved string `json:"resolved,omitempty"`
}

// StyleOptions are the choices offered in the custom style editor.
type StyleOptions struct {
	Colours []string          `json:"colours"`
	Shapes  []string          `json:"shapes"`
	Preset  map[string]string `json:"preset"` // group -> NeverSink style tag
	// Sounds are the PlayAlertSound ids, so the panel and the filter writer
	// cannot drift apart about what the game accepts.
	Sounds []string `json:"sounds"`
}

// Meta is static information for the UI.
type Meta struct {
	Version  string `json:"version"`
	DataDir  string `json:"dataDir"`
	GameDir  string `json:"gameDir"`
	TestMode bool   `json:"testMode"` // writing somewhere other than the game folder
	// MaxItemGroups is how many of their own groups a user may keep.
	MaxItemGroups int `json:"maxItemGroups"`
}

// AppService is the API the panel calls. Its methods are exposed to the
// frontend through generated bindings.
type AppService struct {
	whispers      overlay.Whispers
	stashDisplay  sharedStashDisplay
	campaignGuide *CampaignService
	sales         *TradeService
	stashFeature  *StashService
	economy       *EconomyService
	screen        screenReads
	updates       *UpdateService
	filterEditMu  sync.Mutex
	publishMu     sync.Mutex // orders configChanged
	mcpState      mcpState
	uiThemes      *uitheme.Store
	uiThemeMu     sync.Mutex // serializes persisted changes and window broadcasts
	eng           *engine.Engine
	app           *application.App
	tray          *application.SystemTray
	// panel is the tray window; file dialogs attach to it so the panel does not
	// disappear behind them when it loses focus.
	panel   application.Window
	meta    Meta
	signal  chan struct{}
	started sync.Once
	// relabel rebuilds the tray menu after a language change; the menu is
	// created once at start, so its labels do not follow i18n on their own.
	relabel func()

	// Overlay preferences are application-wide and intentionally separate from
	// filter profiles. The two windows share the latest captured item.
	overlayMu sync.RWMutex
	copying   sync.Mutex // held while the clipboard is lent to the game: an item's copy, a chat line
	// showing is held while the price window is shown for an item, taken over
	// by an AI question or closed for a reason that may be out of date. Never
	// take it on the UI thread: its holders wait for that.
	showing        sync.Mutex
	captures       atomic.Int64 // counts what the price window was asked to show
	quiet          quietPrice
	asking         bool // an AI question is typed in the open price window (overlayMu)
	pob            *PoBService
	settings       settingsStore
	overlayCatalog *overlay.CatalogStore
	overlayTiers   *overlay.TierStore
	live           *trade.LiveManager
	liveSearch     *LiveSearchService
	// notify shows a Windows notification (set by main); a later one with
	// the same id replaces it.
	notify             func(id, title, body string)
	overlaySearches    *overlay.SearchStore
	overlayClient      *trade.Client
	modImpact          impactCache
	observationsMu     sync.Mutex
	overlayEvalMu      sync.Mutex
	overlayEvalCache   map[string]overlayEvaluationCacheEntry
	overlayEvalFlights map[string]*overlayEvaluationFlight
	// searchLangs: search id -> game language of its item (see game_language.go)
	searchLangs     sync.Map
	overlaySnapshot overlay.Snapshot
	// overlayHeight is the compact overlay's height in page pixels (0 = full).
	overlayHeight int
	// gameLog is the game's Client.txt, learned when the game comes to the
	// front (string).
	gameLog atomic.Value
	// explainCache keeps the parsed filter while the file is unchanged.
	explainMu    sync.Mutex
	explainCache explainCache
	// pageZoom is the CSS zoom each in-game window's page applies (setWindowZoom).
	zoomMu         sync.Mutex
	pageZoom       map[string]float64
	overlayDraft   trade.EvaluateRequest
	recentSeller   string // session-only instant-buyout token, protected by overlayMu
	overlayWindow  application.Window
	marketWindow   application.Window
	craftWindow    application.Window
	marketSnapshot *overlay.Snapshot
	settingsWindow application.Window
	settingsOrigin application.Window // UI thread only, for the current visit to settings
	overlayHotkey  string
	confineOnce    sync.Once
	rebindOverlay  func(old, next overlay.Settings) error
	hotkeyCapture  bool
	// Chat command shortcuts held while the game is the active window.
	chatMu     sync.Mutex
	chatKeys   []string
	gameActive atomic.Bool
	// boxesShown is set while the boxes lie over the game: the game or one
	// of the app's small windows over it is the active window (overGame).
	boxesShown atomic.Bool

	// The pathofexile.com session from the browser extension (encrypted on
	// disk) and the state of an ongoing "connect browser" request.
	session        *session.Store
	kakaoSession   *session.Store
	kakaoSessionMu sync.Mutex
	editions       *edition.Source
	adminWarnedPID uint32 // focus watcher only
	link           browserLink

	// profiles talks to the public profile server.
	profiles *PublicProfileService

	expedition expeditionState
	// The same shortcut reads the Well of Souls window: its tier labels come
	// from the craft page's tables in the embedded frontend (frontendFS),
	// and the item's kind from the last item copied (lastItem).
	frontendFS fs.FS
	// localeCatalogs are the modifier lists of the trade site's language
	// editions read so far, by language.
	localeMu       sync.Mutex
	localeCatalogs map[string]*overlay.CatalogStore
	// gamedata is the downloaded game-data pack (craft tables, campaign
	// guide); nil in tests.
	gamedata *gamedata.Store
	well     wellState
	lastItem copiedItem
	// itemInfo holds the item info card's tables and the item alert rules
	// (iteminfo_service.go); sheets the cheat sheets over the game
	// (cheatsheet_service.go).
	links    QuickLinkService
	feedback FeedbackService
	itemInfo ItemInfoService
	sheets   CheatSheetService

	history ExpeditionHistoryService

	invScan invScanState
	ritual  ritualState
	loot    LootService
	// speedrun times each character's campaign from the game's log;
	speedrun SpeedrunService
	// notices are the home panel's notices and new marks.
	home *HomeService
	// boxDrag follows a box being dragged (DragBox); grips are the boxes'
	// handles, by box name.
	boxDrag boxDragState
	boxes   map[string]*gameBox
}

func newAppService(meta Meta) *AppService {
	meta.MaxItemGroups = filter.MaxItemGroups
	settingsPath := filepath.Join(meta.DataDir, "overlay.json")
	sessions := session.New(meta.DataDir)
	settings := loadOverlaySettings(meta.DataDir, settingsPath)
	editions := edition.NewSource(settings.GameEdition, overlay.ObservedGameEdition())
	svc := &AppService{
		editions:           editions,
		uiThemes:           uitheme.New(filepath.Join(meta.DataDir, "ui_themes.json")),
		meta:               meta,
		signal:             make(chan struct{}, 1),
		settings:           settingsStore{path: settingsPath, value: settings},
		overlayCatalog:     overlay.NewCatalogStore(meta.DataDir),
		overlaySearches:    overlay.NewSearchStore(filepath.Join(meta.DataDir, "overlay_searches.json")),
		overlayClient:      trade.NewInteractiveClient(editions, filter.LoadConfig(filepath.Join(meta.DataDir, "config.json")).LeagueName, 0.8),
		overlayEvalCache:   make(map[string]overlayEvaluationCacheEntry),
		overlayEvalFlights: make(map[string]*overlayEvaluationFlight),
		session:            sessions,
		kakaoSession:       session.NewKakao(meta.DataDir),
	}
	// Only the overlay's user-started searches go out signed in; the
	// background exceptional scanner stays anonymous.
	svc.overlayClient.Observe = svc.observeListings
	svc.overlayClient.KakaoSearchName = overlay.KakaoSearchName
	svc.overlayClient.CurrentName = filter.BuiltInGameNames().CurrentName
	svc.overlayCatalog.Rename = filter.BuiltInGameNames().CurrentName
	svc.overlayClient.SetSession(sessions.Load())
	svc.overlayClient.SetKakaoSession(svc.kakaoSession.Load())
	// Before the first load (the language warm-up below starts one): a new
	// version of the app fetches the trade lists again.
	svc.overlayCatalog.FetchAgainFor(meta.Version)
	svc.setupGameLanguages()
	svc.overlayTiers = overlay.NewTierStore(meta.DataDir, svc.overlayCatalog.Load)
	svc.liveSearch = &LiveSearchService{eventOutput: svc, dir: meta.DataDir, settings: &svc.settings,
		overlayClient: svc.overlayClient, overlaySearches: svc.overlaySearches, overlayCatalog: svc.overlayCatalog,
		tagListingStats: svc.tagListingStats, rememberSeller: svc.RememberSeller,
	}
	svc.live = newLiveManager(svc.liveSearch)
	svc.liveSearch.live = svc.live
	svc.profiles = &PublicProfileService{eventOutput: svc, client: profileclient.New(meta.DataDir),
		accountName: svc.publishingAccount, switchProfile: svc.SwitchProfile, applyLanguage: svc.applyLanguage, configChanged: svc.configChanged,
	}
	// Testing points the app at a local profile server instead of the real one.
	if base := os.Getenv("MRW_PROFILE_SERVER"); base != "" {
		svc.profiles.client.Base = base
	}
	svc.settings.lock = &svc.overlayMu
	svc.settings.rebind = func(old, next overlay.Settings) error {
		if svc.rebindOverlay != nil && !svc.hotkeyCapture {
			return svc.rebindOverlay(old, next)
		}
		return nil
	}
	svc.pob = &PoBService{settings: &svc.settings, catalog: svc.overlayCatalog, openFile: func() *application.OpenFileDialogStruct { return svc.app.Dialog.OpenFile() }, dialogOwner: svc.dialogOwner}
	svc.updates = &UpdateService{meta: meta, speedrunLogPath: svc.speedrun.speedrunLogPath}
	svc.home = &HomeService{eventOutput: svc, notices: notices.NewStore(meta.DataDir), version: meta.Version, openPage: svc.openPage}
	svc.subscribeSettings()
	svc.initFeatures()
	return svc
}

// changed is the engine's OnChange hook. It never blocks and never touches
// engine locks; the pump goroutine does the actual work.
func (s *AppService) changed() {
	select {
	case s.signal <- struct{}{}:
	default:
	}
}

// ServiceStartup starts the engine once the application is running.
func (s *AppService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.started.Do(func() {
		s.startSavedMCP()
		cleanAIQuestions(s.meta.DataDir)
		s.eng.Start()
		s.applyMainScale(s.GetOverlaySettings().MainScale)
		s.applyOverlayScale()
		go s.pump()
		go func() {
			_, _ = s.overlayCatalog.Load(ctx)
			// Modifier tiers are only for the market; build them ahead of it.
			enabled := s.settings.Get().Enabled
			if enabled {
				_, _ = s.overlayTiers.Load(ctx)
			}
		}()
		go s.refreshBrowserExtension()
		s.loadInvScanIcons()
		go s.stashFeature.stashLoop(ctx)
		go s.loot.farmLoop(ctx)
		go s.speedrun.speedrunLoop(ctx)
		s.whispers.SetOnMerchant(s.sales.merchantSpoke)
		s.whispers.SetOnWhisper(s.sales.tradeWhisperArrived)
		s.sales.applyTradeWhisperSettings()
		s.whispers.SetOnArea(func(a overlay.Area) {
			s.history.expeditionAreaEntered(a)
			s.loot.lootAreaEntered(a)
			s.campaignGuide.campaignAreaEntered(a)
		})
		go s.sales.tradeHistoryLoop()
		go s.liveSearch.restoreLiveSearches(ctx)
		go s.profiles.followLoop(ctx)
		s.updates.start(ctx)
	})
	return nil
}

// ServiceShutdown stops background work.
func (s *AppService) ServiceShutdown() error {
	s.stopMCP()
	s.stashFeature.CancelStashRecord()
	s.pob.pobClient.Close()
	if s.updates.cancel != nil {
		s.updates.cancel()
	}
	s.live.StopAll()
	s.eng.Stop()
	if err := s.speedrun.store.Flush(); err != nil {
		log.Printf("speedrun: save: %v", err)
	}
	return nil
}

// pump coalesces change signals and pushes state to the panel and tray.
func (s *AppService) pump() {
	var lastTip string
	for range s.signal {
		time.Sleep(200 * time.Millisecond) // coalesce bursts
		st := s.eng.State()
		s.app.Event.Emit("state", st)

		tip := "OpenPoE2 Overlay KR"
		switch {
		case st.Running:
			tip += i18n.T("tray.updating")
		case st.LastError != "":
			tip += i18n.T("tray.lastFailed")
		case st.LastRunAtMs > 0:
			tip += i18n.T("tray.lastSuccess") + time.UnixMilli(st.LastRunAtMs).Format("15:04")
		}
		if tip != lastTip && s.tray != nil {
			s.tray.SetTooltip(tip)
			lastTip = tip
		}
	}
}

// GetMeta returns static app information.
func (s *AppService) GetMeta() Meta { return s.meta }

func (s *AppService) ActiveGameFilterName() string {
	return filter.ActiveGameFilterName(filter.GetPoE2GameDir())
}

// CreatePersonalFilter writes a separate filter file on an explicit request.
func (s *AppService) CreatePersonalFilter(ctx context.Context) (string, error) {
	if err := s.eng.RunOnce(ctx); err != nil {
		return "", err
	}
	return s.eng.State().Last.FilterPath, nil
}

// GetState returns the current engine state.
func (s *AppService) GetState() engine.State { return s.eng.State() }

// GetConfig returns the current settings.
func (s *AppService) GetConfig() filter.Config { return s.eng.Config() }

// SaveConfig stores new settings and returns them normalised.
func (s *AppService) SaveConfig(c filter.Config) (filter.Config, error) {
	s.filterEditMu.Lock()
	defer s.filterEditMu.Unlock()
	// A settings window may have queued this whole-config save before an overlay
	// edit landed. Only the dedicated controls write these fields.
	current := s.eng.Config()
	c.BuildMatch = current.BuildMatch
	var quick *filter.ItemGroup
	for i := range current.ItemGroups {
		if current.ItemGroups[i].ID == filter.QuickGroupID {
			quick = &current.ItemGroups[i]
			break
		}
	}
	groups := make([]filter.ItemGroup, 0, len(c.ItemGroups)+1)
	for _, g := range c.ItemGroups {
		if g.ID != filter.QuickGroupID {
			groups = append(groups, g)
			continue
		}
		if quick != nil {
			groups = append(groups, *quick)
			quick = nil
		}
	}
	if quick != nil {
		if len(groups) >= filter.MaxItemGroups {
			return current, fmt.Errorf("maximum %d groups", filter.MaxItemGroups)
		}
		groups = append(groups, *quick)
	}
	c.ItemGroups = groups
	return s.saveConfig(c)
}

func (s *AppService) saveConfig(c filter.Config) (filter.Config, error) {
	before := i18n.Current()
	// A settings save and a filter edit never change the league: that is
	// PickLeague's, and a profile's when it is switched to. The league in
	// force at the commit is kept, so a save built on settings read before a
	// league pick or a profile switch cannot put the older league back.
	saved, err := s.eng.SetConfigKeepLeague(c)
	if err != nil {
		return saved, err
	}
	s.applyLanguage(saved, before)
	s.configChanged(saved)
	return saved, nil
}

// configChanged tells every window about the settings in force: the tray
// panel and the settings window each hold their own copy, and either can be
// the one that changed it. Whatever settings the caller just saved, the ones
// in force are read here, one caller at a time: two saves that publish in the
// other order than they landed still leave the windows and the live search
// with the later one.
func (s *AppService) configChanged(filter.Config) {
	if s.eng == nil {
		return
	}
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	cfg := s.eng.Config()
	if s.overlayClient != nil {
		s.overlayClient.SetLeague(cfg.LeagueName) // live searches name no league
	}
	if s.app != nil {
		s.app.Event.Emit("config", cfg)
	}
}

// ShowSettings remembers which webview opened settings, including calls from shared components.
func (s *AppService) ShowSettings(ctx context.Context, section string) {
	from, _ := ctx.Value(application.WindowKey).(application.Window)
	application.InvokeSync(func() { s.openSettings(from, section) })
}

func (s *AppService) showSettings(section string) {
	s.ShowSettings(context.Background(), section)
}

func (s *AppService) openSettings(from application.Window, section string) {
	if s.settingsWindow == nil {
		return
	}
	// Following a link inside settings (or a notification while it is open)
	// keeps the original destination.
	if from != s.settingsWindow && (from != nil || !s.settingsWindow.IsVisible()) {
		s.settingsOrigin = from
	}
	if section != "" {
		s.settingsWindow.EmitEvent("settings-section", section)
	}
	s.HidePanel()
	if from != nil && from == s.marketWindow {
		from.Hide() // The always-on-top market can cover the settings window.
	}
	s.settingsWindow.Show()
	s.settingsWindow.UnMinimise()
	s.settingsWindow.Focus()
}

// ReturnFromSettings restores the same window without reloading its selected tab or search.
func (s *AppService) ReturnFromSettings() {
	s.closeSettings(true)
}

func (s *AppService) closeSettings(back bool) {
	_ = s.SetHotkeyCapture(false)
	application.InvokeSync(func() { s.leaveSettings(back) })
}

func (s *AppService) leaveSettings(back bool) {
	if s.settingsWindow == nil || !s.settingsWindow.IsVisible() {
		return
	}
	from := s.settingsOrigin
	s.settingsOrigin = nil
	s.settingsWindow.Hide()
	if from != nil && from == s.marketWindow {
		// Restore the market we put away, even after a normal window close.
		from.Show()
	} else if !back {
		return
	} else if from == nil || from == s.panel || !from.IsVisible() {
		s.showPanel()
		return
	}
	from.UnMinimise()
	from.Focus()
}

// applyLanguage switches the Go side (and the tray menu, which is built once)
// when the settings that just landed carry a different language.
func (s *AppService) applyLanguage(cfg filter.Config, before i18n.Lang) {
	if lang := i18n.Resolve(cfg.Language); lang != before {
		i18n.Set(lang)
		s.refreshQuickLinks()
	}
}

// Profiles lists the saved settings sets for the picker.
func (s *AppService) Profiles() []engine.ProfileInfo { return s.eng.Profiles() }

// SaveProfileAs stores the current settings under a name and makes it active.
func (s *AppService) SaveProfileAs(name string) ([]engine.ProfileInfo, error) {
	if err := s.eng.SaveProfileAs(name); err != nil {
		return s.eng.Profiles(), err
	}
	return s.eng.Profiles(), nil
}

// RenameProfile changes a saved profile's name without duplicating it.
func (s *AppService) RenameProfile(oldName, newName string) ([]engine.ProfileInfo, error) {
	if err := s.eng.RenameProfile(oldName, newName); err != nil {
		return s.eng.Profiles(), err
	}
	return s.eng.Profiles(), nil
}

// SwitchProfile loads another profile, applies it and rewrites the filter, so
// changing what you farm is one click rather than a dozen sliders.
func (s *AppService) SwitchProfile(name string) (filter.Config, error) {
	cfg, err := s.eng.SwitchProfile(name)
	if err != nil {
		return s.eng.Config(), err
	}
	return s.applyProfile(cfg)
}

// applyProfile makes a profile's settings the live ones once the store has
// made it active, and rewrites the filter.
func (s *AppService) applyProfile(cfg filter.Config) (filter.Config, error) {
	before := i18n.Current()
	saved, err := s.eng.SetConfig(cfg)
	if err != nil {
		return saved, err
	}
	s.applyLanguage(saved, before)
	s.configChanged(saved)
	_ = s.eng.UpdateNow()
	return saved, nil
}

// PickLeague is the league menus' choice: Automatic (auto), or league picked
// by hand. The league is set only here; an ordinary settings save keeps the
// league in force (SaveConfig), so a window holding older settings cannot put
// a league back.
func (s *AppService) PickLeague(league string, auto bool) (filter.Config, error) {
	s.filterEditMu.Lock()
	defer s.filterEditMu.Unlock()
	saved, err := s.eng.PickLeague(league, auto)
	if err != nil {
		return saved, err
	}
	s.configChanged(saved)
	return saved, nil
}

// LeagueNote is league when prices or listings from it should say so: it is
// not the current league or a variant of it. "" otherwise.
func (s *AppService) LeagueNote(league string) string {
	return s.eng.LeagueNote(league)
}

// ResetProfile puts the active profile's filter settings back at their
// defaults (see filter.ResetRules) and rewrites the filter.
func (s *AppService) ResetProfile() (filter.Config, error) {
	before := i18n.Current()
	saved, err := s.eng.EditConfig(filter.ResetRules)
	if err != nil {
		return saved, err
	}
	s.applyLanguage(saved, before)
	s.configChanged(saved)
	_ = s.eng.UpdateNow()
	return saved, nil
}

// NewProfile starts a profile with the default filter settings, the app's own
// settings kept (see filter.ResetRules), and switches to it; the profile left
// keeps its settings.
func (s *AppService) NewProfile(name string) (filter.Config, error) {
	before := i18n.Current()
	fresh := filter.ResetRules(s.eng.Config())
	if err := s.eng.NewProfile(name, fresh); err != nil {
		return s.eng.Config(), err
	}
	saved, err := s.eng.SetConfig(fresh)
	if err != nil {
		return saved, err
	}
	s.applyLanguage(saved, before)
	s.configChanged(saved)
	_ = s.eng.UpdateNow()
	return saved, nil
}

// ProfileTemplates lists the ready-made starting points for a new profile.
func (s *AppService) ProfileTemplates() []filter.ProfileTemplate {
	return filter.ProfileTemplates()
}

// NewProfileFromTemplate starts a profile from a template (see
// filter.ProfileTemplate.Apply) and switches to it; the profile left keeps
// its settings. An empty name takes the template's, numbered when a profile
// already carries it.
func (s *AppService) NewProfileFromTemplate(name, template string) (filter.Config, error) {
	tpl, ok := filter.FindProfileTemplate(template)
	if !ok {
		return s.eng.Config(), errors.New("unknown profile template: " + template)
	}
	if strings.TrimSpace(name) == "" {
		var taken []string
		for _, p := range s.eng.Profiles() {
			taken = append(taken, p.Name)
		}
		name = freeProfileName(tpl.Name, taken)
	}
	before := i18n.Current()
	fresh := tpl.Apply(s.eng.Config())
	if err := s.eng.NewProfile(name, fresh); err != nil {
		return s.eng.Config(), err
	}
	saved, err := s.eng.SetConfig(fresh)
	if err != nil {
		return saved, err
	}
	s.applyLanguage(saved, before)
	s.configChanged(saved)
	_ = s.eng.UpdateNow()
	return saved, nil
}

// loadOverlaySettings reads the overlay settings and settles whether the
// panel offers the profile templates as a start: a new install (no config
// yet) does, and records it at once so the card outlives a restart; an
// install from before the card existed does not.
func loadOverlaySettings(dataDir, path string) overlay.Settings {
	s := overlay.LoadSettings(path)
	if overlay.HasStartNotice(path) {
		return s
	}
	if _, err := os.Stat(filepath.Join(dataDir, "config.json")); err == nil {
		s.StartNoticeHidden = true
		return s
	}
	s.StartNoticeHidden = false
	if err := overlay.SaveSettings(path, s); err != nil {
		log.Printf("overlay settings: %v", err)
	}
	return s
}

// freeProfileName returns base, or base with the first number from 2 up that
// no profile in taken carries.
func freeProfileName(base string, taken []string) string {
	used := func(name string) bool {
		for _, t := range taken {
			if strings.EqualFold(strings.TrimSpace(t), name) {
				return true
			}
		}
		return false
	}
	if !used(base) {
		return base
	}
	for n := 2; ; n++ {
		if name := base + " " + strconv.Itoa(n); !used(name) {
			return name
		}
	}
}

// DefaultConfig is a fresh install's settings, for the pages' reset buttons.
func (s *AppService) DefaultConfig() filter.Config {
	c := filter.DefaultConfig()
	c.Normalize()
	return c
}

// DeleteProfile removes a profile and switches away from it when it was
// active. A followed profile stops being followed; a published one is taken
// off the server (its followers keep their last copy).
func (s *AppService) DeleteProfile(name string) (filter.Config, error) {
	s.profiles.linksMu.Lock()
	next, err := s.eng.DeleteProfile(name, s.profiles.unlinkProfile)
	s.profiles.linksMu.Unlock()
	if err != nil {
		return s.eng.Config(), err
	}
	if next == nil {
		return s.eng.Config(), nil
	}
	return s.applyProfile(*next)
}

// ExportProfile writes a profile to a file another player can import.
func (s *AppService) ExportProfile(name string) (string, error) {
	data, err := s.eng.ExportProfile(name)
	if err != nil {
		return "", err
	}
	return s.saveToFile(safeFileName("openpoe2-overlay-kr-profile-"+name)+".json", "JSON", "*.json", data)
}

// ImportProfile adds a profile from a file and switches to it. An empty name
// means the user cancelled the dialog.
func (s *AppService) ImportProfile() (string, error) {
	data, err := s.openFile("JSON", "*.json")
	if err != nil || data == nil {
		return "", err
	}
	name, err := s.eng.ImportProfile(data)
	if err != nil {
		return "", err
	}
	if _, err := s.SwitchProfile(name); err != nil {
		return name, err
	}
	return name, nil
}

// ExportFilter saves a copy of the filter that was last written, for sharing or
// for using it on a machine that does not run this app.
func (s *AppService) ExportFilter() (string, error) {
	st := s.eng.State()
	if st.Last == nil || st.Last.FilterPath == "" {
		return "", errors.New(i18n.T("err.noFilterYet"))
	}
	data, err := os.ReadFile(st.Last.FilterPath)
	if err != nil {
		return "", err
	}
	return s.saveToFile(filepath.Base(st.Last.FilterPath), "Filter", "*.filter", data)
}

// saveToFile asks where to put data and writes it; an empty path means the
// user cancelled.
func (s *AppService) saveToFile(name, filterName, pattern string, data []byte) (string, error) {
	dlg := s.app.Dialog.SaveFile().SetFilename(name).AddFilter(filterName, pattern)
	if w := s.dialogOwner(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// dialogOwner is the window a file dialog belongs to. It has to be a visible
// one: the tray panel hides on focus loss and would take the result with it.
func (s *AppService) dialogOwner() application.Window {
	if s.settingsWindow != nil && s.settingsWindow.IsVisible() {
		return s.settingsWindow
	}
	if s.panel != nil {
		return s.panel
	}
	return nil
}

// pickFile asks for a file and returns its path; "" means cancelled.
func (s *AppService) pickFile(filterName, pattern string) (string, error) {
	dlg := s.app.Dialog.OpenFile().CanChooseFiles(true).AddFilter(filterName, pattern)
	if w := s.dialogOwner(); w != nil {
		dlg = dlg.AttachToWindow(w)
	}
	return dlg.PromptForSingleSelection()
}

// openFile asks for a file and returns its contents; nil means cancelled.
func (s *AppService) openFile(filterName, pattern string) ([]byte, error) {
	path, err := s.pickFile(filterName, pattern)
	if err != nil || path == "" {
		return nil, err
	}
	return os.ReadFile(path)
}

// safeFileName keeps a user-chosen profile name usable as a file name.
func safeFileName(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			return '-'
		}
		return r
	}, s)
}

// Languages lists the interface languages, each named in its own language.
// The first entry follows the Windows display language.
func (s *AppService) Languages() []LanguageOption {
	sys := i18n.Resolve(string(i18n.Auto))
	out := []LanguageOption{{ID: string(i18n.Auto), Label: i18n.Names[sys], Auto: true, Resolved: string(sys)}}
	for _, l := range i18n.Supported {
		out = append(out, LanguageOption{ID: string(l), Label: i18n.Names[l]})
	}
	return out
}

// Themes lists the selectable colour palettes.
func (s *AppService) Themes() []filter.Theme { return filter.LocalizedThemes() }

// NeverSinkThemes lists NeverSink's named styles from the current base filter.
func (s *AppService) NeverSinkThemes() []filter.Theme { return s.eng.NeverSinkThemes() }

// StyleOptions lists the colours and minimap shapes allowed in custom styles.
func (s *AppService) StyleOptions() StyleOptions {
	return StyleOptions{
		Colours: filter.EffectColours,
		Shapes:  filter.IconShapes,
		Preset:  filter.NeverSinkPreset,
		Sounds:  filter.GameSounds,
	}
}

// UserGroupTemplate is the look and sound a new user group starts from, so the
// panel can render its colour picker like the built-in groups.
func (s *AppService) UserGroupTemplate() filter.StyleGroup { return filter.UserGroupTemplate() }

// StyleGroups lists the drop groups whose colours can be changed.
func (s *AppService) StyleGroups() []filter.StyleGroup { return s.eng.StyleGroups() }

// ExportScan asks where to put the scan results and writes them there. It
// returns the chosen path, or an empty string when the user cancels.
func (s *AppService) ExportScan() (string, error) {
	data, err := s.eng.ExportScan()
	if err != nil {
		return "", err
	}
	return s.saveToFile("openpoe2-overlay-kr-scan-"+time.Now().Format("2006-01-02")+".json", "JSON", "*.json", data)
}

// ImportScan asks for a file exported by another player and merges it. A nil
// result means the user cancelled the dialog.
func (s *AppService) ImportScan() (*trade.ImportResult, error) {
	data, err := s.openFile("JSON", "*.json")
	if err != nil || data == nil {
		return nil, err
	}
	res, err := s.eng.ImportScan(data)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Leagues lists the leagues for the picker, live list first, always including
// the one currently configured.
func (s *AppService) Leagues() []string { return s.eng.Leagues() }

// UpdateNow starts a filter update in the background.
func (s *AppService) UpdateNow() error { return s.eng.UpdateNow() }

// SearchItems finds uniques, currency and bases for the custom lists.
func (s *AppService) SearchItems(query string) []insights.SearchItem {
	return s.eng.SearchItems(query, 12)
}

// OpenGameFolder opens the PoE2 filter folder in Explorer.
func (s *AppService) OpenGameFolder() error {
	if s.meta.GameDir == "" {
		return errors.New(i18n.T("err.gameDir"))
	}
	return exec.Command("explorer.exe", s.meta.GameDir).Start()
}

// OpenDataFolder opens the app's data folder in Explorer.
func (s *AppService) OpenDataFolder() error {
	if err := os.MkdirAll(s.meta.DataDir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", s.meta.DataDir).Start()
}

// HidePanel hides the tray panel.
func (s *AppService) HidePanel() {
	if s.tray != nil {
		s.tray.HideWindow()
	}
}

// The tray panel's size in window (DIP) pixels.
const (
	panelWidth  = 800
	panelHeight = 640
)

// fitPanel gives the panel its size again on the screen it is on. A hidden
// window keeps the pixel size it was made with, so one made at 150% stayed
// half again too large on a 100% screen, its page filling only part of it.
func (s *AppService) fitPanel() {
	if s.panel != nil {
		s.panel.SetSize(panelWidth, panelHeight)
	}
}

// showPanel opens the tray panel above the tray icon.
func (s *AppService) showPanel() {
	if s.tray == nil {
		return
	}
	s.fitPanel()
	s.tray.ShowWindow()
}

// togglePanel is the tray icon's click.
func (s *AppService) togglePanel() {
	if s.tray == nil {
		return
	}
	if s.panel != nil && !s.panel.IsVisible() {
		s.fitPanel()
	}
	s.tray.ToggleWindow()
}

// Quit exits the application.
func (s *AppService) Quit() { s.app.Quit() }

// Resolve edition before sales history reads its store, and set window scale before positioning Boxes.
func (s *AppService) subscribeSettings() {
	s.subscribeEdition(&s.settings)
	s.links.subscribeQuickLinks(&s.settings)
	s.pob.subscribePob(&s.settings)
	s.subscribeWindows(&s.settings)
	s.subscribePriceStart(&s.settings)
	s.subscribeChat(&s.settings)
	s.subscribeInventory(&s.settings)
	s.subscribeExpedition(&s.settings)
	s.loot.subscribeLoot(&s.settings)
	s.speedrun.subscribeSpeedrun(&s.settings)
	s.sheets.subscribeSheets(&s.settings)
}
