package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"poe2filter/internal/appupdate"
	"poe2filter/internal/assets"
	"poe2filter/internal/datapack"
	"poe2filter/internal/edition"
	"poe2filter/internal/engine"
	"poe2filter/internal/filter"
	"poe2filter/internal/gamedata"
	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/platform"
	"poe2filter/internal/trade"
	"poe2filter/internal/useragent"
)

func init() {
	application.RegisterEvent[engine.State]("state")
	application.RegisterEvent[PatchStatus]("game-patch")
	application.RegisterEvent[appupdate.State]("app-update")
	application.RegisterEvent[overlay.Snapshot]("overlay-item")
	application.RegisterEvent[trade.EvaluateRequest]("overlay-query")
	application.RegisterEvent[CraftImport]("craft-import")
}

func DefaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "OpenPoE2-Overlay-KR")
	}
	return "."
}

// Options contains the executable's startup parameters. Assets and version
// are supplied by main so embedding and release linker flags stay at the root.
type Options struct {
	Version       string
	Frontend      fs.FS
	DataDir       string
	OutPath       string
	Headless      bool
	Show          bool
	ShowCraft     bool
	DebugPort     int
	ApplyUpdate   string
	WaitPID       int
	CleanupUpdate string
	// GameDataDir, for testing, is a folder laid out like a game-data pack
	// (craft/data/…, campaign/guide.json) used instead of the download.
	GameDataDir string
}

// Run starts the desktop application, or runs the requested headless/update mode.
func Run(opt Options) {
	if opt.ApplyUpdate != "" {
		if err := appupdate.Apply(opt.ApplyUpdate, opt.DataDir, opt.OutPath, opt.WaitPID); err != nil {
			fmt.Fprintln(os.Stderr, "update failed:", err)
			os.Exit(1)
		}
		return
	}
	if opt.CleanupUpdate != "" {
		if exe, err := os.Executable(); err == nil {
			go appupdate.CleanupAfterStart(opt.CleanupUpdate, exe)
		}
	}
	datapack.Load(opt.DataDir)
	opt.Frontend = datapack.Frontend{FS: opt.Frontend}
	if !opt.Headless {
		keepCrashLog(opt.DataDir, opt.Version)
	}

	// The interface language must be known before any text is built: the tray
	// menu and the window title are created once, at start.
	i18n.Set(i18n.Resolve(filter.LoadConfig(filepath.Join(opt.DataDir, "config.json")).Language))

	if opt.Headless {
		setting := overlay.LoadSettings(filepath.Join(opt.DataDir, "overlay.json")).GameEdition
		ed := edition.NewSource(setting, overlay.ObservedGameEdition())
		eng := engine.New(engine.Options{Dir: opt.DataDir, OutPath: opt.OutPath, Edition: ed})
		if err := eng.RunOnce(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "HATA:", err)
			os.Exit(1)
		}
		return
	}

	useragent.Set("OpenPoE2-Overlay-KR", opt.Version)
	svc := newAppService(Meta{
		Version:  opt.Version,
		DataDir:  opt.DataDir,
		GameDir:  filter.GetPoE2GameDir(),
		TestMode: opt.OutPath != "",
	})
	svc.updates.initPatch()
	svc.frontendFS = opt.Frontend
	svc.itemInfo.frontendFS = opt.Frontend
	// MrW's game-data release is not followed: this fork's tables and their
	// Korean texts are built together and arrive as signed data packs
	// (internal/datapack). A review of following it (2026-12-12) found an
	// open craft window mixing two packs' tables, Korean texts that only
	// their numbers tie to a changed row, and no limit on a pack's unpacked
	// size. The store reads a --gamedata folder, with the fork's limits kept
	// in internal/gamedata (no campaign guide, no Korean table from a pack).
	svc.gamedata = newGameDataStore(opt.DataDir, opt.Frontend)
	if opt.GameDataDir != "" {
		if err := svc.gamedata.UseDir(opt.GameDataDir); err != nil {
			log.Printf("gamedata: %s: %v", opt.GameDataDir, err)
		}
	}
	// Lists older than the pack asks for are fetched by their first load.
	svc.overlayCatalog.Renew(context.Background(), svc.gamedata.TradeLists())
	notifier := notifications.New()
	notifier.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error == nil && result.Response.ID == "game-patch" {
			application.InvokeAsync(func() { svc.openSettings(nil, "patchNotes") })
		}
	})
	svc.updates.updater = appupdate.New(appupdate.Options{
		CurrentVersion: opt.Version,
		DataDir:        opt.DataDir,
		Disabled:       opt.OutPath != "" || platform.StoreBuild,
		OnChange:       svc.updates.appUpdateChanged,
	})
	aumid := platform.PackageAUMID()
	toasts := newToastQueue(func(opt notifications.NotificationOptions) {
		var err error
		if aumid != "" {
			err = platform.PushPackagedToast(aumid, opt.Title, opt.Body)
		} else {
			err = notifier.SendNotification(opt)
		}
		if err != nil {
			log.Printf("toast %s: %v", opt.ID, err)
		}
	})
	svc.notify = func(id, title, body string) {
		toasts.Push(notifications.NotificationOptions{ID: id, Title: title, Body: body})
	}
	svc.profiles.notify = svc.notify
	svc.liveSearch.notify = svc.notify
	svc.updates.notify = svc.notify
	svc.updates.notifyAppUpdate = func(version string) {
		toasts.Push(notifications.NotificationOptions{
			ID: "application-update", Title: i18n.T("notify.appUpdateTitle"), Body: i18n.T("notify.appUpdateBody", version),
		})
	}

	var browserArgs []string
	if opt.DebugPort > 0 {
		browserArgs = append(browserArgs, fmt.Sprintf("--remote-debugging-port=%d", opt.DebugPort))
	}

	var tray *application.SystemTray
	app := application.New(application.Options{
		Windows: application.WindowsOptions{
			AdditionalBrowserArgs: browserArgs,
			WndProcInterceptor:    logQuitMessages,
		},
		Name:         "OpenPoE2 Overlay KR",
		Description:  i18n.T("app.description"),
		ErrorHandler: logAppError,
		ShouldQuit:   logQuitRequest,
		OnShutdown:   func() { log.Printf("shutdown: services stopping") },
		Services: []application.Service{
			application.NewService(svc),
			application.NewService(svc.campaignGuide),
			application.NewService(svc.sales),
			application.NewService(svc.stashFeature),
			application.NewService(svc.economy),
			application.NewService(&svc.links),
			application.NewService(&svc.feedback),
			application.NewService(&svc.itemInfo),
			application.NewService(svc.profiles),
			application.NewService(svc.liveSearch),
			application.NewService(&svc.sheets),
			application.NewService(&svc.history),
			application.NewService(&svc.loot),
			application.NewService(&svc.speedrun),
			application.NewService(svc.home),
			application.NewService(svc.updates),
			application.NewService(svc.pob),

			application.NewService(notifier),
			application.NewService(svc.updates.guides),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(opt.Frontend), Middleware: func(next http.Handler) http.Handler {
			return sameOriginRuntime(svc.gamedata.Middleware(next))
		}},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.jy1655.openpoe2-overlay-kr",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if tray != nil {
					svc.showPanel()
				}
			},
		},
	})

	panel := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "panel",
		Title:            "OpenPoE2 Overlay KR",
		Width:            panelWidth,
		Height:           panelHeight,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           !opt.Show,
		DisableResize:    true,
		HideOnEscape:     true,
		HideOnFocusLost:  !opt.Show,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
		URL:              "/",
	})
	// Closing the panel only hides it; the app keeps running in the tray.
	panel.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		panel.Hide()
		e.Cancel()
	})

	overlayWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "overlay",
		Title:            "OpenPoE2 Overlay KR",
		Width:            520,
		Height:           760,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		DisableResize:    true,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
		HideOnEscape:     true,
		URL:              "/?view=overlay",
	})
	overlayWindow.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		if !opt.Show && shouldClosePrice(svc.priceCloseMode(), priceBlur) && !overlayWindow.IsFocused() {
			svc.HideOverlay()
		}
	})
	overlayWindow.OnWindowEvent(events.Common.WindowHide, func(*application.WindowEvent) { svc.syncPriceInput() })
	overlayWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		overlayWindow.Hide()
		e.Cancel()
	})

	marketWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "market",
		Title:            "OpenPoE2 Overlay KR · Market",
		Width:            680,
		Height:           840,
		MinWidth:         560,
		MinHeight:        650,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		HideOnEscape:     true,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
		URL:              "/?view=market",
	})
	marketWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		marketWindow.Hide()
		e.Cancel()
	})

	craftWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "craft", Title: "OpenPoE2 Overlay KR · Craft", Width: 1120, Height: 820,
		MinWidth: 760, MinHeight: 560, Frameless: true, AlwaysOnTop: true,
		Hidden: !opt.ShowCraft, HideOnEscape: true,
		BackgroundColour: svc.uiThemeBackground(),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true}, URL: "/?view=craft",
	})
	craftWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		craftWindow.Hide()
		e.Cancel()
	})

	svc.createBoxes(app)

	// The tracker: an ordinary window meant to stay open beside the game
	// (another monitor), its tabs filled by the logs and the trade site.
	trackerWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "tracker",
		Title:            "OpenPoE2 Overlay KR · Tracker",
		Width:            1080,
		Height:           760,
		MinWidth:         720,
		MinHeight:        480,
		Frameless:        true,
		Hidden:           true,
		BackgroundColour: svc.uiThemeBackground(),
		URL:              "/?view=tracker",
	})
	trackerWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		trackerWindow.Hide()
		e.Cancel()
	})

	// Settings live in a window of their own: an ordinary one that stays open
	// beside the game, so a colour can be changed and tried with Reload
	// without the panel vanishing on every click in between.
	settingsWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "settings",
		Title:            "OpenPoE2 Overlay KR",
		Width:            980,
		Height:           700,
		MinWidth:         760,
		MinHeight:        520,
		Frameless:        true,
		Hidden:           true,
		BackgroundColour: svc.uiThemeBackground(),
		URL:              "/?view=settings",
	})
	settingsWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		svc.closeSettings(false)
		e.Cancel()
	})

	trayMenu := func() *application.Menu {
		m := app.NewMenu()
		m.Add(i18n.T("tray.open")).OnClick(func(*application.Context) { svc.showPanel() })
		m.Add(i18n.T("tray.settings")).OnClick(func(*application.Context) { svc.showSettings("") })
		m.Add(i18n.T("tray.tracker")).OnClick(func(*application.Context) { svc.sales.ShowTracker() })
		links := m.AddSubmenu(i18n.T("links.title"))
		for _, link := range svc.links.QuickLinks() {
			links.Add(link.Label).OnClick(func(*application.Context) { _ = svc.links.OpenQuickLink(link.ID) })
		}
		m.Add(i18n.T("tray.update")).OnClick(func(*application.Context) { _ = svc.UpdateNow() })
		if !platform.StoreBuild {
			st := svc.updates.updater.State()
			if st.Status == "available" || st.Status == "ready" {
				menu := m.AddSubmenu(i18n.T("patch.newApp", st.LatestVersion))
				menu.Add(i18n.T("patch.notes")).OnClick(func(*application.Context) { _ = svc.updates.OpenAppUpdatePage() })
				if st.CanInstall {
					menu.Add(i18n.T("patch.install")).OnClick(func(*application.Context) {
						svc.showPanel()
						go func() {
							if svc.updates.updater.State().Status == "available" {
								if _, err := svc.updates.DownloadAppUpdate(); err != nil {
									return
								}
							}
							_ = svc.updates.InstallAppUpdate()
						}()
					})
				}
			}
			m.Add(i18n.T("tray.appUpdate")).OnClick(func(*application.Context) {
				svc.showPanel()
				go func() { _, _ = svc.updates.CheckForAppUpdate() }()
			})
		}
		m.AddSeparator()
		m.Add(i18n.T("tray.openFolder")).OnClick(func(*application.Context) { _ = svc.OpenGameFolder() })
		m.AddSeparator()
		m.Add(i18n.T("tray.quit")).OnClick(func(*application.Context) { app.Quit() })
		return m
	}

	tray = app.SystemTray.New()
	tray.SetIcon(assets.Tray)
	tray.SetTooltip("OpenPoE2 Overlay KR")
	tray.SetMenu(trayMenu())
	svc.relabel = func() { tray.SetMenu(trayMenu()) }
	tray.AttachWindow(panel).WindowOffset(8).OnClick(svc.togglePanel)

	svc.updates.app = app
	svc.updates.relabel = svc.relabel
	svc.app, svc.tray, svc.panel = app, tray, panel
	svc.overlayWindow, svc.marketWindow, svc.settingsWindow = overlayWindow, marketWindow, settingsWindow
	svc.craftWindow = craftWindow
	svc.sales.trackerWindow = trackerWindow
	// Chat commands and the panel hotkey have their own registration path.
	actions := svc.hotkeyActions()
	shortcuts := func(s overlay.Settings) []shortcut { return overlayShortcuts(s, actions) }
	register := func(list []shortcut) error {
		var done []string
		for _, sc := range list {
			key := sc.key
			if err := svc.registerShortcut(key, sc.action); err != nil {
				for _, k := range done {
					svc.unregisterShortcut(k)
				}
				return fmt.Errorf("%s: %w", key, err)
			}
			done = append(done, key)
		}
		return nil
	}
	svc.rebindOverlay = func(old, next overlay.Settings) error {
		if err := next.DistinctHotkeys(); next.Enabled && err != nil {
			return err
		}
		previous, wanted := shortcuts(old), shortcuts(next)
		if slices.EqualFunc(previous, wanted, func(a, b shortcut) bool { return a.id == b.id && a.key == b.key }) {
			return nil
		}
		for _, sc := range previous {
			svc.unregisterShortcut(sc.key)
		}
		svc.overlayHotkey = ""
		if err := register(wanted); err != nil {
			if register(previous) == nil && old.Enabled {
				svc.overlayHotkey = old.Hotkey
			}
			return err
		}
		if next.Enabled {
			svc.overlayHotkey = next.Hotkey
		}
		return nil
	}
	panel.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		svc.overlayMu.Lock()
		defer svc.overlayMu.Unlock()
		if initial := svc.settings.Get(); initial.Enabled && !svc.hotkeyCapture && svc.overlayHotkey == "" {
			if err := svc.rebindOverlay(overlay.Settings{}, initial); err != nil {
				// A taken market shortcut must not cost the price check.
				log.Printf("overlay shortcuts: %v", err)
				if svc.registerShortcut(initial.Hotkey, svc.captureOverlay) == nil {
					svc.overlayHotkey = initial.Hotkey
				}
			}
		}
	})
	svc.eng = engine.New(engine.Options{
		Edition:  svc.editions,
		Dir:      opt.DataDir,
		OutPath:  opt.OutPath,
		OnChange: svc.changed,
		OnConfig: svc.configChanged,
		Notify: func(title, body string) {
			toasts.Push(notifications.NotificationOptions{
				ID: "filter-updated", Title: title, Body: body,
			})
		},
	})

	svc.overlayClient.SetLeague(svc.eng.Config().LeagueName)
	svc.profiles.eng = svc.eng
	go svc.watchGameFocus()
	go svc.keepTradeLists(context.Background())
	err := app.Run()
	log.Printf("app.Run returned: %v", err)
	if err != nil {
		log.Fatal(err)
	}
}

type shortcut struct {
	id     string
	key    string
	action func()
}

func overlayShortcuts(s overlay.Settings, actions map[string]func()) []shortcut {
	if !s.Enabled {
		return nil
	}
	var list []shortcut
	for _, h := range overlay.HotkeyTable() {
		if h.ID == "speedrun" && !s.SpeedrunBox || h.ID == "inventory_scan" && s.InventoryScan == overlay.ScanOff {
			continue
		}
		if key := h.Binding(&s); key != "" {
			list = append(list, shortcut{h.ID, key, actions[h.ID]})
		}
	}
	return list
}

func (svc *AppService) hotkeyActions() map[string]func() {
	return map[string]func(){
		"check":  svc.captureOverlay,
		"market": svc.toggleMarketFromHotkey,
		"craft":  svc.toggleCraftFromHotkey,
		"guide": func() {
			if err := svc.campaignGuide.updateCampaignBox(nil); err != nil {
				log.Printf("toggle guide: %v", err)
			}
		},
		"seller":           svc.travelToRecentSeller,
		"db":               func() { svc.captureItem("db") },
		"links":            svc.toggleLinksBox,
		"quick_filter":     func() { svc.captureItem("quick") },
		"hide":             svc.captureHide,
		"info":             svc.captureInfo,
		"sheet":            func() { go svc.sheets.stepCheatSheet() },
		"ai":               svc.OpenAIQuestion,
		"expedition":       svc.captureExpedition,
		"tracker":          svc.sales.toggleTracker,
		"expedition_undo":  func() { svc.history.UndoExpeditionChoice() },
		"expedition_reset": func() { svc.history.ResetExpeditionMap() },
		"stash":            func() { go svc.stashFeature.scanStash() },
		"ritual":           func() { go svc.captureRitual() },
		"speedrun":         func() { go svc.speedrun.ToggleSpeedrunExpanded() },
		"inventory_scan":   func() { go svc.captureInventory() },
		"screenshot":       func() { go svc.reportScreenshotFromHotkey() },
	}
}

// newGameDataStore is the store of MrW's game-data pack. The pack's min_app
// names an upstream version, so it is compared with the upstream release
// this fork merged (gamedata.MergedUpstream), not with the fork's own.
func newGameDataStore(dataDir string, frontend fs.FS) *gamedata.Store {
	s := gamedata.New(filepath.Join(dataDir, "gamedata"), gamedata.MergedUpstream, builtInCraftTime(frontend))
	s.OnChange = useGameDataTables
	s.Own = func(name string) ([]byte, error) {
		if frontend == nil {
			return nil, fs.ErrNotExist
		}
		data, err := fs.ReadFile(frontend, "frontend/dist/craft/data/"+name)
		if err != nil {
			data, err = fs.ReadFile(frontend, "craft/data/"+name)
		}
		return data, err
	}
	return s
}

// builtInCraftTime is when the craft tables and rules built into the app
// were made; a game-data pack's craft part is used only when newer.
func builtInCraftTime(frontend fs.FS) time.Time {
	if frontend == nil {
		return time.Time{}
	}
	for _, dir := range []string{"frontend/dist/craft/data", "craft/data"} {
		t, err := gamedata.CraftTime(func(name string) ([]byte, error) { return fs.ReadFile(frontend, dir+"/"+name) })
		if err == nil {
			return t
		}
	}
	return time.Time{}
}
