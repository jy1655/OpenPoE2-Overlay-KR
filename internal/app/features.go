package app

import (
	"errors"
	"image"

	"poe2filter/internal/expeditionhistory"
	"poe2filter/internal/lootlog"
	"poe2filter/internal/prices"
	"poe2filter/internal/speedrun"
)

type eventOutput interface {
	eventsAvailable() bool
	emit(string, any)
}

type boxPlacement interface {
	box(string) *gameBox
	finishPlacement(string, bool, bool) bool
	syncBox(string, func() bool, func(image.Rectangle) image.Rectangle)
	boxDPI() float64
}

type priceData interface {
	prices() *prices.Snapshot
	valueUnit() string
}

func (s *AppService) initFeatures() {
	dir := s.meta.DataDir
	s.stashFeature = newStashService(dir, stashDependencies{
		eventOutput: s, priceData: s, stashScreen: s,
		box: s.box, gameLanguage: s.gameLanguage,
	}, &s.settings, s.overlayClient, s.overlayCatalog, &s.stashDisplay)
	s.sales = newTradeService(dir, salesDependencies{
		boxPlacement: s, eventOutput: s, priceData: s,
		hidePanel: s.HidePanel, syncGrip: s.syncGrip, typeTradeWhisperLine: s.typeTradeWhisperLine,
	}, &s.settings, s.overlayClient, &s.whispers, &s.stashFeature.highlight)
	s.links = QuickLinkService{settings: &s.settings, edition: s.overlayClient.Edition, showSettings: s.ShowSettings, openPage: s.openPage, refresh: s.refreshQuickLinks}
	s.feedback = FeedbackService{
		meta: s.meta, settings: &s.settings, gameLanguage: s.gameLanguage,
		editionName: func() string { return s.overlayClient.Edition().DisplayName() },
		redact:      s.feedbackRedactor, openPage: s.openPage,
		setClipboard:    func(body string) bool { return s.app.Clipboard.SetText(body) },
		capture:         func() (*screenRead, error) { return s.beginRead(&s.screen.feedback, readOptions{}) },
		feedbackWindows: s.feedbackWindows,
	}
	s.itemInfo = ItemInfoService{dir: dir, currentItem: s.currentItem, previewSound: s.PreviewGameSound}
	s.sheets = CheatSheetService{eventOutput: s, boxPlacement: s, settings: &s.settings, dir: dir, pickFile: s.pickFile}
	s.history = ExpeditionHistoryService{
		eventOutput: s, boxPlacement: s, priceData: s, settings: &s.settings,
		store: expeditionhistory.New(dir), expedition: &s.expedition,
		league: s.overlayClient.League, sessionStart: s.sales.sessionStart,
	}
	s.loot = LootService{boxPlacement: s, eventOutput: s, priceData: s, lootLog: lootlog.New(dir), settings: &s.settings, autoScan: &s.autoScan, league: func() string { return s.overlayClient.League() }, logPath: s.logPath, trackerVisible: s.sales.trackerVisible, invScanMode: s.invScanMode, closeAfterIfDue: s.closeAfterIfDue, saveToFile: s.saveToFile}
	s.speedrun = SpeedrunService{store: speedrun.NewStore(dir), settings: &s.settings, eventOutput: s, boxPlacement: s, logPath: s.logPath, trackerVisible: func() bool { return s.sales.trackerVisible() }}
	s.campaignGuide = newCampaignService(dir, campaignDependencies{
		boxPlacement: s, eventOutput: s, campaignWorld: s, openPage: s.openPage,
	}, &s.settings, screenPanels{s}, s.speedrun.store)
	s.economy = newEconomyService(dir, s.prices)
}

func (s *AppService) eventsAvailable() bool { return s.app != nil }

func (s *AppService) emit(name string, value any) { s.app.Event.Emit(name, value) }

func (s *AppService) box(name string) *gameBox { return s.boxes[name] }

func (s *AppService) prices() *prices.Snapshot { return s.eng.Prices() }

func (s *AppService) valueUnit() string { return s.eng.Config().MinValueUnit }

func (s *AppService) captureSource() captureSource { return s.screen.captureSource() }

func (s *AppService) logPath() string { path, _ := s.gameLog.Load().(string); return path }

func (s *AppService) openPage(url string) error {
	if s.app == nil {
		return errors.New("no app")
	}
	return s.app.Browser.OpenURL(url)
}

func (s *AppService) inForeground() bool { return s.captureSource().foregroundGame() != 0 }

func (s *AppService) boxesVisible() bool { return s.boxesShown.Load() }
