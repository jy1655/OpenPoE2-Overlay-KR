package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"poe2filter/internal/appupdate"
	"poe2filter/internal/assets"
	"poe2filter/internal/datapack"
	"poe2filter/internal/engine"
	"poe2filter/internal/filter"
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
		kakao := useKakao(setting, "")
		eng := engine.New(engine.Options{Dir: opt.DataDir, OutPath: opt.OutPath, Kakao: func() bool { return kakao }})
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
	svc.initPatch()
	svc.frontendFS = opt.Frontend
	notifier := notifications.New()
	notifier.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error == nil && result.Response.ID == "game-patch" {
			application.InvokeAsync(func() { svc.ShowSettings("patchNotes") })
		}
	})
	svc.updater = appupdate.New(appupdate.Options{
		CurrentVersion: opt.Version,
		DataDir:        opt.DataDir,
		Disabled:       opt.OutPath != "" || platform.StoreBuild,
		OnChange:       svc.appUpdateChanged,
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
	svc.notifyAppUpdate = func(version string) {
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
			application.NewService(notifier),
			application.NewService(svc.patch.guides),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(opt.Frontend), Middleware: sameOriginRuntime},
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

	// Expedition's price labels: a transparent window laid over the game that
	// lets clicks through and never takes focus (WS_EX_NOACTIVATE on top of
	// what Wails sets for a click-through window), so the game keeps the keys.
	const expeditionExStyle = 0x08000000 | 0x00080000 | 0x00010000 | 0x80 | 0x20 | 0x8 // NOACTIVATE, LAYERED, CONTROLPARENT, TOOLWINDOW, TRANSPARENT, TOPMOST
	expeditionWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "expedition", Title: "OpenPoE2 Overlay KR · Expedition", Width: 800, Height: 600,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=expedition",
	})
	expeditionWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		expeditionWindow.Hide()
		e.Cancel()
	})

	// The earnings overlay: like the Expedition labels, a see-through window
	// over the game that lets clicks through and never takes focus.
	earningsWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "earnings", Title: "OpenPoE2 Overlay KR · Earnings", Width: earningsWidth, Height: earningsHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=earnings",
	})
	earningsWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		earningsWindow.Hide()
		e.Cancel()
	})

	// The Expedition reward chosen in the current map, in a box of its own.
	expeditionStripWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "expstrip", Title: "OpenPoE2 Overlay KR · Expedition", Width: expeditionStripNameWidth, Height: expeditionStripMaxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=expstrip",
	})
	expeditionStripWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		expeditionStripWindow.Hide()
		e.Cancel()
	})

	// The inventory's currency worth: like the Expedition labels, a
	// see-through window over the game that lets clicks through.
	invScanWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "invscan", Title: "OpenPoE2 Overlay KR · Inventory", Width: 800, Height: 600,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=invscan",
	})
	stashWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "stash", Title: "OpenPoE2 Overlay KR · Stash", Width: 800, Height: 600,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType: application.BackgroundTypeTransparent, BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true, Windows: application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle}, URL: "/?view=stash",
	})
	stashWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { stashWindow.Hide(); e.Cancel() })
	svc.stashWindow = stashWindow
	svc.saleCellWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "sale-cell", Title: "OpenPoE2 Overlay KR", Width: 40, Height: 40,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType: application.BackgroundTypeTransparent, BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true, Windows: application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle}, URL: "/sale-cell.html",
	})
	invScanWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		invScanWindow.Hide()
		e.Cancel()
	})

	// The inventory scan's state (the next map's base, the last map's
	// gain), in a box of its own.
	lootBoxWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "lootbox", Title: "OpenPoE2 Overlay KR · Map loot", Width: lootBoxWidth, Height: lootBoxMaxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=lootbox",
	})
	lootBoxWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		lootBoxWindow.Hide()
		e.Cancel()
	})

	// What to watch for in the campaign area the player is in.
	campaignBoxWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "campaignbox", Title: "OpenPoE2 Overlay KR · Campaign", Width: campaignBoxWidth, Height: campaignBoxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=campaignbox",
	})
	campaignBoxWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		campaignBoxWindow.Hide()
		e.Cancel()
	})

	// The campaign's run clock and splits.
	speedrunBoxWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "speedrunbox", Title: "OpenPoE2 Overlay KR · Speedrun", Width: speedrunBoxWidth, Height: speedrunBoxHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=speedrunbox",
	})
	speedrunBoxWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		speedrunBoxWindow.Hide()
		e.Cancel()
	})

	// The cheat sheets the sheet shortcut shows over the game.
	sheetWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "cheatsheet", Title: "OpenPoE2 Overlay KR · Cheat sheet", Width: sheetWidth, Height: sheetHeight,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:    application.BackgroundTypeTransparent,
		BackgroundColour:  application.NewRGBA(0, 0, 0, 0),
		IgnoreMouseEvents: true,
		Windows:           application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: expeditionExStyle},
		URL:               "/?view=cheatsheet",
	})
	sheetWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		sheetWindow.Hide()
		e.Cancel()
	})
	svc.sheets.window = sheetWindow

	// Buyers' trade whispers: like a grip, the window takes the mouse for
	// its buttons but never the focus, and is only as tall as its cards.
	tradeWhisperWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "tradewhispers", Title: "OpenPoE2 Overlay KR · Whispers", Width: tradeWhisperWidth, Height: tradeWhisperCardH,
		InitialPosition: application.WindowXY, X: -20000, Y: -20000,
		Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: 0x08000000 | 0x80 | 0x8}, // NOACTIVATE, TOOLWINDOW, TOPMOST
		URL:              "/?view=tradewhispers",
	})
	tradeWhisperWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		tradeWhisperWindow.Hide()
		e.Cancel()
	})

	// Each box's grip: a small window by its top-right corner that, unlike
	// the box, takes the mouse (still never the focus), to drag it.
	const gripExStyle = 0x08000000 | 0x80 | 0x8 // NOACTIVATE, TOOLWINDOW, TOPMOST
	grips := map[string]application.Window{}
	for _, box := range boxNames {
		// Made off the screen: a grip not shown yet still drew its blank
		// page in the middle of the screen, over every window.
		grip := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: "grip-" + box, Title: "OpenPoE2 Overlay KR · Grip", Width: gripWidth, Height: gripHeight,
			InitialPosition: application.WindowXY, X: -20000, Y: -20000,
			Frameless: true, AlwaysOnTop: true, Hidden: true, DisableResize: true,
			BackgroundType:   application.BackgroundTypeTransparent,
			BackgroundColour: application.NewRGBA(0, 0, 0, 0),
			Windows:          application.WindowsWindow{HiddenOnTaskbar: true, ExStyle: gripExStyle},
			URL:              "/?view=grip&box=" + box,
		})
		grip.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			grip.Hide()
			e.Cancel()
		})
		grips[box] = grip
	}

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
		_ = svc.SetHotkeyCapture(false)
		settingsWindow.Hide()
		e.Cancel()
	})

	svc.linksWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "quicklinks", Title: "OpenPoE2 Overlay KR", Width: 310, Height: 440, AlwaysOnTop: true, Hidden: true, Frameless: true,
		BackgroundColour: svc.uiThemeBackground(), Windows: application.WindowsWindow{HiddenOnTaskbar: true}, URL: "/?view=quicklinks",
	})
	svc.linksWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { svc.linksWindow.Hide(); e.Cancel() })

	trayMenu := func() *application.Menu {
		m := app.NewMenu()
		m.Add(i18n.T("tray.open")).OnClick(func(*application.Context) { svc.showPanel() })
		m.Add(i18n.T("tray.settings")).OnClick(func(*application.Context) { svc.ShowSettings("") })
		m.Add(i18n.T("tray.tracker")).OnClick(func(*application.Context) { svc.ShowTracker() })
		links := m.AddSubmenu(i18n.T("links.title"))
		for _, link := range svc.QuickLinks() {
			links.Add(link.Label).OnClick(func(*application.Context) { _ = svc.OpenQuickLink(link.ID) })
		}
		m.Add(i18n.T("tray.update")).OnClick(func(*application.Context) { _ = svc.UpdateNow() })
		if !platform.StoreBuild {
			st := svc.updater.State()
			if st.Status == "available" || st.Status == "ready" {
				menu := m.AddSubmenu(i18n.T("patch.newApp", st.LatestVersion))
				menu.Add(i18n.T("patch.notes")).OnClick(func(*application.Context) { _ = svc.OpenAppUpdatePage() })
				if st.CanInstall {
					menu.Add(i18n.T("patch.install")).OnClick(func(*application.Context) {
						svc.showPanel()
						go func() {
							if svc.updater.State().Status == "available" {
								if _, err := svc.DownloadAppUpdate(); err != nil {
									return
								}
							}
							_ = svc.InstallAppUpdate()
						}()
					})
				}
			}
			m.Add(i18n.T("tray.appUpdate")).OnClick(func(*application.Context) {
				svc.showPanel()
				go func() { _, _ = svc.CheckForAppUpdate() }()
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

	svc.app, svc.tray, svc.panel = app, tray, panel
	svc.overlayWindow, svc.marketWindow, svc.settingsWindow = overlayWindow, marketWindow, settingsWindow
	svc.craftWindow = craftWindow
	svc.expeditionWindow = expeditionWindow
	svc.trackerWindow, svc.earningsWindow = trackerWindow, earningsWindow
	svc.expeditionStripWindow = expeditionStripWindow
	svc.invScanWindow, svc.lootBoxWindow = invScanWindow, lootBoxWindow
	svc.campaignBoxWindow = campaignBoxWindow
	svc.speedrunBoxWindow = speedrunBoxWindow
	svc.tradeWhisperWindow = tradeWhisperWindow
	svc.grips = grips
	// Price check (Alt+E), market (Alt+M) and craft (Alt+F) shortcuts
	// exist only while the overlay is switched on.
	shortcuts := func(s overlay.Settings) [][2]any {
		if !s.Enabled {
			return nil
		}
		list := [][2]any{{s.Hotkey, svc.captureOverlay}, {s.MarketHotkey, svc.toggleMarketFromHotkey}, {s.CraftHotkey, svc.toggleCraftFromHotkey}}
		if s.GuideHotkey != "" {
			list = append(list, [2]any{s.GuideHotkey, func() {
				if err := svc.updateCampaignBox(nil); err != nil {
					log.Printf("toggle guide: %v", err)
				}
			}})
		}
		if s.SellerHotkey != "" {
			list = append(list, [2]any{s.SellerHotkey, svc.travelToRecentSeller})
		}
		if s.DBHotkey != "" {
			list = append(list, [2]any{s.DBHotkey, func() { svc.captureItem("db") }})
		}
		if s.LinksHotkey != "" {
			list = append(list, [2]any{s.LinksHotkey, func() {
				if svc.linksWindow.IsVisible() {
					svc.linksWindow.Hide()
				} else {
					svc.positionOverlayWindow(svc.linksWindow)
					svc.linksWindow.Show()
					svc.linksWindow.Focus()
				}
			}})
		}
		if s.QuickFilterHotkey != "" {
			list = append(list, [2]any{s.QuickFilterHotkey, func() { svc.captureItem("quick") }})
		}
		if s.HideHotkey != "" {
			list = append(list, [2]any{s.HideHotkey, svc.captureHide})
		}
		if s.InfoHotkey != "" {
			list = append(list, [2]any{s.InfoHotkey, svc.captureInfo})
		}
		if s.SheetHotkey != "" {
			list = append(list, [2]any{s.SheetHotkey, func() { go svc.stepCheatSheet() }})
		}
		if s.AIHotkey != "" {
			list = append(list, [2]any{s.AIHotkey, svc.OpenAIQuestion})
		}
		if s.ExpeditionHotkey != "" {
			list = append(list, [2]any{s.ExpeditionHotkey, svc.captureExpedition})
		}
		if s.TrackerHotkey != "" {
			list = append(list, [2]any{s.TrackerHotkey, svc.toggleTracker})
		}
		if s.ExpeditionUndoHotkey != "" {
			list = append(list, [2]any{s.ExpeditionUndoHotkey, func() { svc.UndoExpeditionChoice() }})
		}
		if s.ExpeditionResetHotkey != "" {
			list = append(list, [2]any{s.ExpeditionResetHotkey, func() { svc.ResetExpeditionMap() }})
		}
		if s.StashHotkey != "" {
			list = append(list, [2]any{s.StashHotkey, func() { go svc.scanStash(true) }})
		}
		if s.RitualHotkey != "" {
			list = append(list, [2]any{s.RitualHotkey, func() { go svc.captureRitual() }})
		}
		if s.SpeedrunBox && s.SpeedrunHotkey != "" {
			list = append(list, [2]any{s.SpeedrunHotkey, func() { go svc.ToggleSpeedrunExpanded() }})
		}
		if s.InventoryScan != overlay.ScanOff && s.InventoryScanHotkey != "" {
			list = append(list, [2]any{s.InventoryScanHotkey, func() { go svc.captureInventory() }})
		}
		return list
	}
	register := func(list [][2]any) error {
		var done []string
		for _, sc := range list {
			key := sc[0].(string)
			if err := svc.registerShortcut(key, sc[1].(func())); err != nil {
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
		for _, sc := range shortcuts(old) {
			svc.unregisterShortcut(sc[0].(string))
		}
		svc.overlayHotkey = ""
		if err := register(shortcuts(next)); err != nil {
			if register(shortcuts(old)) == nil && old.Enabled {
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
		if initial := svc.overlaySettings; initial.Enabled && !svc.hotkeyCapture && svc.overlayHotkey == "" {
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
		Kakao:    func() bool { return svc.overlayClient.Host() == trade.KakaoHost },
		Dir:      opt.DataDir,
		OutPath:  opt.OutPath,
		OnChange: svc.changed,
		OnConfig: svc.configChanged,
		Written:  svc.filterWritten,
		Notify: func(title, body string) {
			toasts.Push(notifications.NotificationOptions{
				ID: "filter-updated", Title: title, Body: body,
			})
		},
	})

	go svc.watchGameFocus()
	err := app.Run()
	log.Printf("app.Run returned: %v", err)
	if err != nil {
		log.Fatal(err)
	}
}
