package app

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/wailsapp/wails/v3/pkg/application"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"poe2filter/internal/appupdate"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/datapack"
	"poe2filter/internal/guides"
	"poe2filter/internal/i18n"
	"poe2filter/internal/prices"
)

type PatchStatus struct {
	Version string   `json:"version"`
	Date    int64    `json:"date"`
	Stale   []string `json:"stale"`
}
type UpdateService struct {
	meta            Meta
	updater         *appupdate.Manager
	app             *application.App
	relabel         func()
	notify          func(string, string, string)
	notifyAppUpdate func(string)
	cancel          context.CancelFunc
	speedrunLogPath func() string
	check           sync.Mutex
	mu              sync.Mutex
	status          PatchStatus
	guides          *guides.Service
}

func (s *UpdateService) ActiveDataPack() bool { return datapack.WorkerPath() != "" }

func (s *UpdateService) GetPatchStatus() PatchStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}
func (s *UpdateService) initPatch() {
	s.guides = guides.NewService(s.meta.DataDir)
	raw, _ := os.ReadFile(filepath.Join(s.meta.DataDir, "game-patch.json"))
	var prev PatchStatus
	if json.Unmarshal(raw, &prev) != nil {
		prev = PatchStatus{}
	}
	prev.Stale = datapack.Stale(datapack.Sets(), prev.Version, prev.Date)
	s.status = prev
}
func (s *UpdateService) CheckGamePatch(ctx context.Context) PatchStatus {
	return s.checkGamePatch(ctx, true)
}
func (s *UpdateService) checkGamePatch(ctx context.Context, force bool) PatchStatus {
	s.check.Lock()
	defer s.check.Unlock()
	prev := s.GetPatchStatus()
	path := s.speedrunLogPath()
	if path == "" {
		path = `C:\Daum Games\Path of Exile2\logs\KakaoClient.txt`
	}
	v := datapack.Newest(prev.Version, datapack.LogVersion(path))
	date := prev.Date
	index := s.guides.PatchNoteIndex(ctx, force)
	if len(index.Entries) > 0 {
		entry := index.Entries[0]
		v = datapack.Newest(v, entry.Version)
		date = max(date, entry.Date)
	}
	return s.recordGamePatch(v, date)
}
func (s *UpdateService) recordGamePatch(v string, date int64) PatchStatus {
	prev := s.GetPatchStatus()
	st := PatchStatus{v, date, datapack.Stale(datapack.Sets(), v, date)}
	if v != prev.Version || date != prev.Date {
		raw, _ := json.Marshal(st)
		path := filepath.Join(s.meta.DataDir, "game-patch.json")
		if err := prices.WriteFileAtomic(path, raw); err != nil {
			log.Printf("save game patch state: %v", err)
		}
	}
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
	if v != "" && v != prev.Version && s.notify != nil {
		s.notify("game-patch", i18n.T("patch.detected", v), i18n.T("patch.openNotes"))
	}
	if s.app != nil {
		s.app.Event.Emit("game-patch", st)
	}
	return st
}
func (s *UpdateService) CheckDataUpdate(ctx context.Context) (string, error) {
	if s.meta.TestMode {
		return "", errors.New("data updates disabled in test mode")
	}
	return datapack.Check(ctx, s.meta.DataDir)
}
func (s *UpdateService) AutoDownloadUpdates() bool {
	_, err := os.Stat(filepath.Join(s.meta.DataDir, "auto-download-updates"))
	return err == nil
}
func (s *UpdateService) SetAutoDownloadUpdates(enabled bool) error {
	path := filepath.Join(s.meta.DataDir, "auto-download-updates")
	if enabled {
		return prices.WriteFileAtomic(path, nil)
	}
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (s *UpdateService) scheduledChecks(ctx context.Context) {
	if s.meta.TestMode {
		return
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		next := 24 * time.Hour
		st, err := s.updater.CheckIfDue(ctx)
		s.notifyAvailableUpdate()
		if err == nil && st.CheckedAtMs > 0 {
			next = time.Until(time.UnixMilli(st.CheckedAtMs).Add(24 * time.Hour))
			next = max(time.Second, next)
		}
		if err == nil && st.Status == "available" && st.CanInstall && s.AutoDownloadUpdates() {
			_, _ = s.updater.Download(ctx)
		}
		s.checkGamePatch(ctx, false)
		timer.Reset(next)
	}
}

// GetAppUpdateState returns the cached application-update status without doing
// network work, so opening the settings panel stays instant.
func (s *UpdateService) GetAppUpdateState() appupdate.State {
	if s.updater == nil {
		return appupdate.State{Status: "disabled", CurrentVersion: s.meta.Version}
	}
	return s.updater.State()
}

// CheckForAppUpdate checks GitHub Releases now, regardless of the daily timer.
func (s *UpdateService) CheckForAppUpdate() (appupdate.State, error) {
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
func (s *UpdateService) DownloadAppUpdate() (appupdate.State, error) {
	if s.updater == nil {
		return appupdate.State{}, errors.New("application updater is not available")
	}
	return s.updater.Download(context.Background())
}

// InstallAppUpdate starts the staged updater and exits this process. The
// updater waits until Windows releases this executable before replacing it.
func (s *UpdateService) InstallAppUpdate() error {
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
func (s *UpdateService) OpenAppUpdatePage() error {
	if s.updater == nil {
		return errors.New("application updater is not available")
	}
	url := s.updater.State().ReleaseURL
	if !strings.HasPrefix(url, appupdate.ReleasePagePrefix) {
		return errors.New("invalid application update page")
	}
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

func (s *UpdateService) appUpdateChanged(st appupdate.State) {
	if s.app != nil {
		s.app.Event.Emit("app-update", st)
		if s.relabel != nil && st.Status != "downloading" {
			application.InvokeAsync(s.relabel)
		}
	}
}

func (s *UpdateService) notifyAvailableUpdate() {
	if s.updater == nil || s.notifyAppUpdate == nil {
		return
	}
	if version := s.updater.TakeNotification(); version != "" {
		s.notifyAppUpdate(version)
	}
}
func (s *UpdateService) start(ctx context.Context) {
	if s.updater != nil {
		var updateCtx context.Context
		updateCtx, s.cancel = context.WithCancel(ctx)
		go s.scheduledChecks(updateCtx)
	}
}
