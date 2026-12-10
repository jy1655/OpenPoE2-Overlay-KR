package app

import (
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"poe2filter/internal/edition"
	"poe2filter/internal/feedback"
	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
	"poe2filter/internal/session"
	"poe2filter/internal/speedrun"
)

// Bug reports and feature requests (Settings > App > 버그·제안). There is
// no server: the form becomes a GitHub issue of jy1655/OpenPoE2-Overlay-KR that the
// player sends from the browser. PreviewFeedback builds the title and body,
// the player reads them, and SendFeedback opens the issue page with exactly
// that text (on the clipboard instead when the address would be too long).
// Screenshots are saved to a file to attach by hand; nothing is uploaded.

type FeedbackService struct {
	meta            Meta
	settings        settingsAccess
	gameLanguage    func() string
	editionName     func() string
	redact          func() feedback.Redactor
	setClipboard    func(string) bool
	openPage        func(string) error
	capture         func() (*screenRead, error)
	feedbackWindows func() []uintptr
}

// FeedbackRequest is the form.
type FeedbackRequest struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Diagnostics bool   `json:"diagnostics"`
}

// FeedbackPreview is what will be sent; Fits is false when the body is too
// long for the address and goes by the clipboard.
type FeedbackPreview struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Fits  bool   `json:"fits"`
}

// FeedbackResult tells how the issue page was opened.
type FeedbackResult struct {
	// Copied: the body was put on the clipboard to paste.
	Copied bool `json:"copied"`
}

// ScreenshotResult is a saved screenshot: Shown is its path with the user's
// folder written as %USERPROFILE%.
type ScreenshotResult struct {
	Path  string `json:"path"`
	Shown string `json:"shown"`
}

// PreviewFeedback builds the issue from the form.
func (s *FeedbackService) PreviewFeedback(req FeedbackRequest) (FeedbackPreview, error) {
	if req.Kind != feedback.KindBug && req.Kind != feedback.KindFeature {
		return FeedbackPreview{}, errors.New("unknown kind")
	}
	if strings.TrimSpace(req.Title) == "" {
		return FeedbackPreview{}, errors.New("title is empty")
	}
	r := feedback.Report{Kind: req.Kind, Title: req.Title, Description: req.Description}
	if req.Diagnostics {
		d := s.feedbackDiagnostics()
		r.Diag = &d
	}
	red := s.redact()
	title := red.Redact(feedback.Title(r))
	body := feedback.Body(r, red)
	_, fits := feedback.IssueURL(req.Kind, title, body)
	return FeedbackPreview{Title: title, Body: body, Fits: fits}, nil
}

// SendFeedback opens the new-issue page with the previewed title and body.
func (s *FeedbackService) SendFeedback(kind, title, body string) (FeedbackResult, error) {
	if kind != feedback.KindBug && kind != feedback.KindFeature {
		return FeedbackResult{}, errors.New("unknown kind")
	}
	if strings.TrimSpace(title) == "" {
		return FeedbackResult{}, errors.New("title is empty")
	}
	u, fits := feedback.IssueURL(kind, title, body)
	res := FeedbackResult{}
	if !fits {
		if !s.setClipboard(body) {
			return res, errors.New("clipboard")
		}
		res.Copied = true
	}
	return res, s.openPage(u)
}

// feedbackRedactor takes the user's folder, the account and character
// names and the session values out of what is sent.
func (s *AppService) feedbackRedactor() feedback.Redactor {
	red := feedback.Redactor{}
	if home, err := os.UserHomeDir(); err == nil {
		red.Home = home
	}
	for _, store := range []*session.Store{s.session, s.kakaoSession} {
		if store == nil {
			continue
		}
		if name := store.AccountName(); name != "" {
			red.Names = append(red.Names, name)
			// The account name without its "#1234" tag can show too.
			if base, _, ok := strings.Cut(name, "#"); ok {
				red.Names = append(red.Names, base)
			}
		}
		red.Secrets = append(red.Secrets, store.Load())
	}
	if s.speedrun.store != nil {
		s.speedrun.store.With(func(b *speedrun.Book) bool {
			for _, r := range b.Runs {
				red.Names = append(red.Names, r.Char)
			}
			red.Names = append(red.Names, b.Slice.Char)
			return false
		})
	}
	if s.campaignGuide != nil {
		red.Names = append(red.Names, s.campaignGuide.characterNames()...)
	}
	return red
}

// feedbackDiagnostics gathers "진단 정보 포함".
func (s *FeedbackService) feedbackDiagnostics() feedback.Diagnostics {
	st := s.settings.Get()
	effective := s.editionName()
	setting := map[string]string{edition.Kakao().ID(): edition.Kakao().DisplayName(), edition.International().ID(): edition.International().DisplayName()}[st.GameEdition]
	if setting == "" {
		setting = "자동"
	}
	gameLang := s.gameLanguage()
	if gameLang == "" {
		gameLang = "en"
	}
	d := feedback.Diagnostics{
		AppVersion:   s.meta.Version,
		Windows:      feedback.WindowsVersion(),
		Edition:      fmt.Sprintf("%s (설정: %s)", effective, setting),
		UILanguage:   string(i18n.Current()),
		GameLanguage: gameLang,
		Features:     enabledFeatures(st),
		Errors:       feedback.LastErrors(readTail(filepath.Join(s.meta.DataDir, "crash.log"), 256<<10)),
	}
	return d
}

// enabledFeatures names the overlay features turned on.
func enabledFeatures(st overlay.Settings) []string {
	out := []string{}
	add := func(on bool, name string) {
		if on {
			out = append(out, name)
		}
	}
	add(st.Enabled, "overlay")
	add(st.ChatEnabled, "chat_commands")
	add(st.ObserveListings, "observe_listings")
	add(st.TradeHistory, "trade_history")
	add(st.EarningsOverlay, "earnings_overlay")
	add(st.InventoryScan != "" && st.InventoryScan != overlay.ScanOff, "inventory_scan:"+st.InventoryScan)
	add(st.StashAuto, "stash_auto")
	add(st.CampaignBox, "campaign_box")
	add(st.SpeedrunBox, "speedrun_box")
	add(st.TradeWhispers.Enabled, "trade_whispers")
	add(st.AutoScale, "auto_scale")
	if st.UIScale != 0 && st.UIScale != 100 {
		out = append(out, fmt.Sprintf("ui_scale:%d", st.UIScale))
	}
	return out
}

// readTail reads at most the last max bytes of a file ("" when missing).
func readTail(path string, max int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil && fi.Size() > max {
		_, _ = f.Seek(fi.Size()-max, io.SeekStart)
	}
	raw, _ := io.ReadAll(io.LimitReader(f, max))
	return string(raw)
}

// screenshotDir is where screenshots for reports are saved.
func (s *FeedbackService) screenshotDir() string {
	return filepath.Join(s.meta.DataDir, "screenshots")
}

// SaveGameScreenshot saves the game window's picture as a PNG for the
// player to attach to the issue by hand. The app's own windows over the
// game are left out of the picture.
func (s *FeedbackService) SaveGameScreenshot() (ScreenshotResult, error) {
	frame, err := s.capture()
	if err != nil {
		return ScreenshotResult{}, err
	}
	defer frame.close()
	img, err := frame.picture(frame.client, func() func() {
		var excluded []uintptr
		for _, hwnd := range s.feedbackWindows() {
			if hwnd != 0 && overlay.ExcludeFromCapture(hwnd, true) {
				excluded = append(excluded, hwnd)
			}
		}
		return func() {
			for _, hwnd := range excluded {
				overlay.ExcludeFromCapture(hwnd, false)
			}
		}
	})
	if err != nil {
		return ScreenshotResult{}, err
	}
	dir := s.screenshotDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ScreenshotResult{}, err
	}
	path := filepath.Join(dir, "openpoe2-overlay-kr-"+time.Now().Format("20060102-150405")+".png")
	f, err := os.Create(path)
	if err != nil {
		return ScreenshotResult{}, err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		os.Remove(path)
		return ScreenshotResult{}, err
	}
	if err := f.Close(); err != nil {
		return ScreenshotResult{}, err
	}
	red := feedback.Redactor{}
	if home, err := os.UserHomeDir(); err == nil {
		red.Home = home
	}
	return ScreenshotResult{Path: path, Shown: red.Redact(path)}, nil
}

// feedbackWindows are the app's windows a screenshot leaves out: the
// settings window and the panel, which can lie over the game.
func (s *AppService) feedbackWindows() []uintptr {
	var out []uintptr
	if s.settingsWindow != nil && s.settingsWindow.IsVisible() {
		out = append(out, uintptr(s.settingsWindow.NativeWindow()))
	}
	if s.panel != nil && s.panel.IsVisible() {
		out = append(out, uintptr(s.panel.NativeWindow()))
	}
	return out
}

// OpenScreenshotFolder shows the screenshots' folder in Explorer.
func (s *FeedbackService) OpenScreenshotFolder() error {
	dir := s.screenshotDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return exec.Command("explorer.exe", dir).Start()
}
