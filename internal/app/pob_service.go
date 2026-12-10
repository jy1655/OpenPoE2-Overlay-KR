package app

import (
	"errors"
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"path/filepath"
	"poe2filter/internal/filter"

	"poe2filter/internal/overlay"
	"poe2filter/internal/pob"
)

type PoBService struct {
	settings    settingsAccess
	pobClient   pob.Client
	openFile    func() *application.OpenFileDialogStruct
	dialogOwner func() application.Window
}

func (s *PoBService) CompareWithBuild(item, buildFile, skill, language string) (*pob.Result, error) {
	settings := s.settings.Get()
	if settings.PoBBuild == "" {
		return nil, nil
	}
	if settings.PoBBuild != buildFile {
		skill = ""
	}
	result, err := s.pobClient.Compare(settings.PoBFolder, settings.PoBBuild, item, skill)
	if err == nil && language == "ko" {
		loc := overlay.LocaleByLang("ko")
		result.MainSkill = loc.GemDisplayName(result.MainSkill)
		for i := range result.Skills {
			result.Skills[i].Name = loc.GemDisplayName(result.Skills[i].Name)
		}
	}
	return result, err
}

func (s *PoBService) PickPoBPath(build bool) (string, error) {
	settings := s.settings.Get()
	dir := settings.PoBFolder
	if dir == "" {
		dir = pob.DetectFolder()
	}
	dlg := s.openFile().CanChooseFiles(build).CanChooseDirectories(!build)
	if build {
		dlg.AddFilter("PoB XML", "*.xml")
		if settings.PoBBuild != "" {
			dir = filepath.Dir(settings.PoBBuild)
		} else if dir != "" {
			dir = filepath.Join(dir, "Builds")
		}
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		dlg.SetDirectory(dir)
	}
	if w := s.dialogOwner(); w != nil {
		dlg.AttachToWindow(w)
	}
	return dlg.PromptForSingleSelection()
}

func (s *PoBService) subscribePob(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.PoBBuild != next.PoBBuild || old.PoBFolder != next.PoBFolder {
			s.pobClient.Close()
		}
	})
}

func (s *PoBService) ExportBuildPlanner() (string, error) {
	settings := s.settings.Get()
	dir := filter.GetPoE2GameDir()
	if dir == "" {
		return "", errors.New("Path of Exile 2 Documents folder missing")
	}
	raw, err := s.pobClient.ExportPlanner(settings.PoBFolder, settings.PoBBuild)
	if err != nil {
		return "", err
	}
	return pob.WritePlanner(filepath.Join(dir, "BuildPlanner"), raw)
}
