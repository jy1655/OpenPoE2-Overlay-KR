package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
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
type patchChecker struct {
	check  sync.Mutex
	mu     sync.Mutex
	status PatchStatus
	guides *guides.Service
}

func (s *AppService) ActiveDataPack() bool { return datapack.WorkerPath() != "" }

func (s *AppService) GetPatchStatus() PatchStatus {
	s.patch.mu.Lock()
	defer s.patch.mu.Unlock()
	return s.patch.status
}
func (s *AppService) initPatch() {
	s.patch.guides = guides.NewService(s.meta.DataDir)
	raw, _ := os.ReadFile(filepath.Join(s.meta.DataDir, "game-patch.json"))
	var prev PatchStatus
	if json.Unmarshal(raw, &prev) != nil {
		prev = PatchStatus{}
	}
	prev.Stale = datapack.Stale(datapack.Sets(), prev.Version, prev.Date)
	s.patch.status = prev
}
func (s *AppService) CheckGamePatch(ctx context.Context) PatchStatus {
	return s.checkGamePatch(ctx, true)
}
func (s *AppService) checkGamePatch(ctx context.Context, force bool) PatchStatus {
	s.patch.check.Lock()
	defer s.patch.check.Unlock()
	prev := s.GetPatchStatus()
	path := s.speedrunLogPath()
	if path == "" {
		path = `C:\Daum Games\Path of Exile2\logs\KakaoClient.txt`
	}
	v := datapack.Newest(prev.Version, datapack.LogVersion(path))
	date := prev.Date
	index := s.patch.guides.PatchNoteIndex(ctx, force)
	if len(index.Entries) > 0 {
		entry := index.Entries[0]
		v = datapack.Newest(v, entry.Version)
		date = max(date, entry.Date)
	}
	return s.recordGamePatch(v, date)
}
func (s *AppService) recordGamePatch(v string, date int64) PatchStatus {
	prev := s.GetPatchStatus()
	st := PatchStatus{v, date, datapack.Stale(datapack.Sets(), v, date)}
	if v != prev.Version || date != prev.Date {
		raw, _ := json.Marshal(st)
		path := filepath.Join(s.meta.DataDir, "game-patch.json")
		if err := prices.WriteFileAtomic(path, raw); err != nil {
			log.Printf("save game patch state: %v", err)
		}
	}
	s.patch.mu.Lock()
	s.patch.status = st
	s.patch.mu.Unlock()
	if v != "" && v != prev.Version && s.notify != nil {
		s.notify("game-patch", i18n.T("patch.detected", v), i18n.T("patch.openNotes"))
	}
	if s.app != nil {
		s.app.Event.Emit("game-patch", st)
	}
	return st
}
func (s *AppService) CheckDataUpdate(ctx context.Context) (string, error) {
	if s.meta.TestMode {
		return "", errors.New("data updates disabled in test mode")
	}
	return datapack.Check(ctx, s.meta.DataDir)
}
func (s *AppService) AutoDownloadUpdates() bool {
	_, err := os.Stat(filepath.Join(s.meta.DataDir, "auto-download-updates"))
	return err == nil
}
func (s *AppService) SetAutoDownloadUpdates(enabled bool) error {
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
func (s *AppService) scheduledChecks(ctx context.Context) {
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
