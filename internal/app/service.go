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

	"poe2filter/internal/appupdate"
	"poe2filter/internal/campaign"
	"poe2filter/internal/engine"
	"poe2filter/internal/expeditionhistory"
	"poe2filter/internal/filter"
	"poe2filter/internal/i18n"
	"poe2filter/internal/insights"
	"poe2filter/internal/lootlog"
	"poe2filter/internal/notices"
	"poe2filter/internal/overlay"
	"poe2filter/internal/pob"
	"poe2filter/internal/profileclient"
	"poe2filter/internal/session"
	"poe2filter/internal/speedrun"
	"poe2filter/internal/trade"
	"poe2filter/internal/tradehistory"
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
	patch        patchChecker
	filterEditMu sync.Mutex
	mcpState     mcpState
	economyMu    sync.Mutex
	economyNext  time.Time
	uiThemes     *uitheme.Store
	uiThemeMu    sync.Mutex // serializes persisted changes and window broadcasts
	eng          *engine.Engine
	updater      *appupdate.Manager
	app          *application.App
	tray         *application.SystemTray
	// panel is the tray window; file dialogs attach to it so the panel does not
	// disappear behind them when it loses focus.
	panel   application.Window
	meta    Meta
	signal  chan struct{}
	started sync.Once
	// relabel rebuilds the tray menu after a language change; the menu is
	// created once at start, so its labels do not follow i18n on their own.
	relabel func()
	// notifyAppUpdate is supplied by main after the platform notification
	// service exists. The manager remembers the last notified version.
	notifyAppUpdate func(string)
	updateCancel    context.CancelFunc

	// Overlay preferences are application-wide and intentionally separate from
	// filter profiles. The two windows share the latest captured item.
	overlayMu           sync.RWMutex
	pobClient           pob.Client
	overlaySettings     overlay.Settings
	overlaySettingsPath string
	overlayCatalog      *overlay.CatalogStore
	overlayTiers        *overlay.TierStore
	live                *trade.LiveManager
	liveAlert           liveAlerts
	liveMu              sync.Mutex // guards live_searches.json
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
	linksWindow    application.Window
	recentSeller   string // session-only instant-buyout token, protected by overlayMu
	overlayWindow  application.Window
	marketWindow   application.Window
	craftWindow    application.Window
	marketSnapshot *overlay.Snapshot
	settingsWindow application.Window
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
	whispers   overlay.Whispers
	// reloadDue is when a filter the game has not reloaded yet was written
	// (Unix nanoseconds; 0: none), see filter_reload.go.
	reloadDue atomic.Int64

	// The pathofexile.com session from the browser extension (encrypted on
	// disk) and the state of an ongoing "connect browser" request.
	session         *session.Store
	kakaoSession    *session.Store
	kakaoSessionMu  sync.Mutex
	observedEdition string // guarded by overlayMu
	adminWarnedPID  uint32 // focus watcher only
	link            browserLink

	// profiles talks to the public profile server.
	profiles *profileclient.Client

	// expeditionWindow lays price labels over the game beside Expedition's
	// Runeshape Combinations panel (Alt+Q); expedition holds what it shows.
	expeditionWindow application.Window
	expedition       expeditionState
	// The same shortcut reads the Well of Souls window: its tier labels come
	// from the craft page's tables in the embedded frontend (frontendFS),
	// and the item's kind from the last item copied (lastItem).
	frontendFS fs.FS
	well       wellState
	lastItem   copiedItem
	// itemInfo holds the item info card's tables and the item alert rules
	// (iteminfo_service.go); sheets the cheat sheets over the game
	// (cheatsheet_service.go).
	itemInfo itemInfoState
	sheets   sheetState

	// The tracker window (kept open beside the game) and the earnings
	// overlay; history is the trade history they show.
	trackerWindow  application.Window
	earningsWindow application.Window
	history        tradeHistoryState
	expeditionLog  *expeditionhistory.Store
	// earningsPlacing is set while the earnings overlay is being dragged.
	earningsPlacing atomic.Bool
	// expeditionStripWindow shows the Expedition reward chosen in the
	// current map; expeditionPlacing is set while it is being dragged.
	expeditionStripWindow application.Window
	expeditionPlacing     atomic.Bool

	// invScanWindow shows the inventory's currency worth over the game
	// (the inventory scan's shortcut); invScan holds the icons and the card.
	invScanWindow  application.Window
	invScan        invScanState
	saleCellWindow application.Window
	stashWindow    application.Window
	stash          stashState
	ritual         ritualState
	publicStash    publicStashState
	lootLog        *lootlog.Store
	// farmFollow keeps one read of the game's log into the loot log's
	// session at a time.
	farmFollow sync.Mutex
	// lootBoxWindow shows the inventory scan's state over the game;
	// lootPlacing is set while it is being dragged.
	lootBoxWindow application.Window
	lootPlacing   atomic.Bool
	// campaignBoxWindow says what to watch for in the campaign area
	// campaignArea (the id the game logs); campaignPlacing is set while it
	// is being dragged.
	campaignBoxWindow application.Window
	campaignArea      atomic.Value
	campaignPlacing   atomic.Bool
	// campaignPanels hides the campaign box while the inventory is open.
	campaignPanels panelHider
	// campaignLayoutAt is the layout picture the campaign box shows, of the
	// area's pictures (campaign_layout.go).
	campaignLayoutAt atomic.Int32
	// speedrun times each character's campaign from the game's log;
	// speedrunBoxWindow shows the run's clock and splits over the game,
	// speedrunPlacing is set while it is being dragged.
	speedrun          *speedrun.Store
	speedrunBoxWindow application.Window
	speedrunPlacing   atomic.Bool
	// notices are the home panel's notices and "new" marks (home_service.go);
	// progress is each character's campaign checklist and memos.
	notices  *notices.Store
	progress *campaign.ProgressStore
	// tradeWhisperWindow shows buyers' trade whispers over the game, the
	// cards in tradeWhisper (trade_whisper_service.go).
	tradeWhisperWindow application.Window
	tradeWhisper       tradeWhisperState
	// boxDrag follows a box being dragged (DragBox); grips are the boxes'
	// handles, by box name.
	boxDrag boxDragState
	grips   map[string]application.Window
	// autoScan is the automatic inventory scan's state (autoScanLoop).
	autoScan autoScanState
}

func newAppService(meta Meta) *AppService {
	meta.MaxItemGroups = filter.MaxItemGroups
	settingsPath := filepath.Join(meta.DataDir, "overlay.json")
	sessions := session.New(meta.DataDir)
	svc := &AppService{
		uiThemes:            uitheme.New(filepath.Join(meta.DataDir, "ui_themes.json")),
		meta:                meta,
		signal:              make(chan struct{}, 1),
		overlaySettingsPath: settingsPath,
		overlaySettings:     loadOverlaySettings(meta.DataDir, settingsPath),
		overlayCatalog:      overlay.NewCatalogStore(meta.DataDir),
		overlaySearches:     overlay.NewSearchStore(filepath.Join(meta.DataDir, "overlay_searches.json")),
		overlayClient:       trade.NewInteractiveClient(filter.LoadConfig(filepath.Join(meta.DataDir, "config.json")).LeagueName, 0.8),
		overlayEvalCache:    make(map[string]overlayEvaluationCacheEntry),
		overlayEvalFlights:  make(map[string]*overlayEvaluationFlight),
		session:             sessions,
		kakaoSession:        session.NewKakao(meta.DataDir),
		profiles:            profileclient.New(meta.DataDir),
		history: tradeHistoryState{
			store:      tradehistory.New(meta.DataDir),
			kakaoStore: tradehistory.New(filepath.Join(meta.DataDir, "kakao")),
			appStart:   time.Now(),
			kick:       make(chan struct{}, 1),
		},
		expeditionLog: expeditionhistory.New(meta.DataDir),
		lootLog:       lootlog.New(meta.DataDir),
		speedrun:      speedrun.NewStore(meta.DataDir),
		notices:       notices.NewStore(meta.DataDir),
		progress:      campaign.NewProgressStore(meta.DataDir),
	}
	// Only the overlay's user-started searches go out signed in; the
	// background exceptional scanner stays anonymous.
	svc.overlayClient.Observe = svc.observeListings
	svc.overlayClient.SetSession(sessions.Load())
	svc.overlayClient.SetKakaoSession(svc.kakaoSession.Load())
	svc.applyEditionLocked()
	svc.setupGameLanguages()
	svc.overlayTiers = overlay.NewTierStore(meta.DataDir, svc.overlayCatalog.Load)
	svc.live = newLiveManager(svc)
	// Testing points the app at a local profile server instead of the real one.
	if base := os.Getenv("MRW_PROFILE_SERVER"); base != "" {
		svc.profiles.Base = base
	}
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
			s.overlayMu.RLock()
			enabled := s.overlaySettings.Enabled
			s.overlayMu.RUnlock()
			if enabled {
				_, _ = s.overlayTiers.Load(ctx)
			}
		}()
		go s.refreshBrowserExtension()
		s.loadInvScanIcons()
		go s.autoScanLoop(ctx)
		go s.stashLoop(ctx)
		go s.farmLoop(ctx)
		go s.speedrunLoop(ctx)
		go s.campaignPanelLoop(ctx)
		s.whispers.SetOnMerchant(s.merchantSpoke)
		s.whispers.SetOnLoaded(s.loadingScreenOver)
		s.whispers.SetOnWhisper(s.tradeWhisperArrived)
		s.applyTradeWhisperSettings()
		s.whispers.SetOnArea(func(a overlay.Area) {
			s.expeditionAreaEntered(a)
			s.lootAreaEntered(a)
			s.campaignAreaEntered(a)
		})
		go s.tradeHistoryLoop()
		go s.restoreLiveSearches(ctx)
		go s.followLoop(ctx)
		if s.updater != nil {
			var updateCtx context.Context
			updateCtx, s.updateCancel = context.WithCancel(ctx)
			go s.scheduledChecks(updateCtx)
		}
	})
	return nil
}

// ServiceShutdown stops background work.
func (s *AppService) ServiceShutdown() error {
	s.stopMCP()
	s.CancelStashRecord()
	s.pobClient.Close()
	if s.updateCancel != nil {
		s.updateCancel()
	}
	s.live.StopAll()
	s.eng.Stop()
	if err := s.speedrun.Flush(); err != nil {
		log.Printf("speedrun: save: %v", err)
	}
	return nil
}

func (s *AppService) appUpdateChanged(st appupdate.State) {
	if s.app != nil {
		s.app.Event.Emit("app-update", st)
		if s.relabel != nil && st.Status != "downloading" {
			application.InvokeAsync(s.relabel)
		}
	}
}

func (s *AppService) notifyAvailableUpdate() {
	if s.updater == nil || s.notifyAppUpdate == nil {
		return
	}
	if version := s.updater.TakeNotification(); version != "" {
		s.notifyAppUpdate(version)
	}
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
	saved, err := s.eng.SetConfig(c)
	if err != nil {
		return saved, err
	}
	s.applyLanguage(saved, before)
	s.configChanged(saved)
	return saved, nil
}

// configChanged tells every window about settings that just landed: the tray
// panel and the settings window each hold their own copy, and either can be
// the one that changed it.
func (s *AppService) configChanged(cfg filter.Config) {
	if s.overlayClient != nil {
		s.overlayClient.SetLeague(cfg.LeagueName) // live searches name no league
	}
	if s.app != nil {
		s.app.Event.Emit("config", cfg)
	}
}

// ShowSettings opens the settings window, on a given section when one is
// named, and puts the tray panel away: the two are never needed at once.
func (s *AppService) ShowSettings(section string) {
	if s.settingsWindow == nil {
		return
	}
	if section != "" {
		s.settingsWindow.EmitEvent("settings-section", section)
	}
	s.HidePanel()
	s.settingsWindow.Show()
	s.settingsWindow.UnMinimise()
	s.settingsWindow.Focus()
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

// ResetProfile puts the active profile's filter settings back at their
// defaults (see filter.ResetRules) and rewrites the filter.
func (s *AppService) ResetProfile() (filter.Config, error) {
	before := i18n.Current()
	saved, err := s.eng.SetConfig(filter.ResetRules(s.eng.Config()))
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
	removed, next, err := s.eng.DeleteProfile(name)
	if err != nil {
		return s.eng.Config(), err
	}
	if removed.Follow != nil || removed.PublicID != "" {
		go func() {
			ctx, cancel := s.profileCtx()
			defer cancel()
			if removed.Follow != nil {
				_, _ = s.profiles.Follow(ctx, removed.Follow.ID, false)
			}
			if removed.PublicID != "" {
				_ = s.profiles.Unpublish(ctx, removed.PublicID)
			}
		}()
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
func (s *AppService) StyleGroups() []filter.StyleGroup { return filter.LocalizedStyleGroups() }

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

// GetAppUpdateState returns the cached application-update status without doing
// network work, so opening the settings panel stays instant.
func (s *AppService) GetAppUpdateState() appupdate.State {
	if s.updater == nil {
		return appupdate.State{Status: "disabled", CurrentVersion: s.meta.Version}
	}
	return s.updater.State()
}

// CheckForAppUpdate checks GitHub Releases now, regardless of the daily timer.
func (s *AppService) CheckForAppUpdate() (appupdate.State, error) {
	if s.updater == nil {
		return appupdate.State{}, errors.New("application updater is not available")
	}
	ctx := context.Background()
	st, err := s.updater.Check(ctx)
	if err == nil {
		s.notifyAvailableUpdate()
		if st.Status == "available" && st.CanInstall && s.AutoDownloadUpdates() {
			return s.updater.Download(ctx)
		}
	}
	return st, err
}

// DownloadAppUpdate downloads and verifies the release executable.
func (s *AppService) DownloadAppUpdate() (appupdate.State, error) {
	if s.updater == nil {
		return appupdate.State{}, errors.New("application updater is not available")
	}
	return s.updater.Download(context.Background())
}

// InstallAppUpdate starts the staged updater and exits this process. The
// updater waits until Windows releases this executable before replacing it.
func (s *AppService) InstallAppUpdate() error {
	if s.updater == nil {
		return errors.New("application updater is not available")
	}
	if err := s.updater.LaunchInstaller(); err != nil {
		return err
	}
	go func() {
		time.Sleep(250 * time.Millisecond)
		s.app.Quit()
	}()
	return nil
}

// OpenAppUpdatePage opens the trusted GitHub release page in the default
// browser. Only URLs originating from the fixed GitHub API are accepted.
func (s *AppService) OpenAppUpdatePage() error {
	if s.updater == nil {
		return errors.New("application updater is not available")
	}
	url := s.updater.State().ReleaseURL
	if !strings.HasPrefix(url, appupdate.ReleasePagePrefix) {
		return errors.New("invalid application update page")
	}
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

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
