package app

import (
	"os"
	"path/filepath"

	"poe2filter/internal/overlay"
	"poe2filter/internal/pob"
)

func (s *AppService) CompareWithBuild(item, buildFile, skill, language string) (*pob.Result, error) {
	settings := s.GetOverlaySettings()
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

func (s *AppService) PickPoBPath(build bool) (string, error) {
	settings := s.GetOverlaySettings()
	dir := settings.PoBFolder
	if dir == "" {
		dir = pob.DetectFolder()
	}
	dlg := s.app.Dialog.OpenFile().CanChooseFiles(build).CanChooseDirectories(!build)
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

func (s *AppService) subscribePob(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.PoBBuild != next.PoBBuild || old.PoBFolder != next.PoBFolder {
			s.pobClient.Close()
		}
	})
}
