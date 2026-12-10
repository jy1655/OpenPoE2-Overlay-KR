package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/filter"
	"poe2filter/internal/overlay"
	"poe2filter/internal/pob"
)

type PoBService struct {
	catalog     *overlay.CatalogStore
	thumbnails  itemThumbnailCache
	settings    settingsAccess
	pobClient   pob.Client
	openFile    func() *application.OpenFileDialogStruct
	dialogOwner func() application.Window
}

func (s *PoBService) CompareWithBuild(item, buildFile, skill, language, itemLang string) (*pob.Result, error) {
	settings := s.settings.Get()
	if settings.PoBBuild == "" {
		return nil, nil
	}
	if settings.PoBBuild != buildFile {
		skill = ""
	}
	result, err := s.pobClient.Compare(settings.PoBFolder, settings.PoBBuild, item, skill)
	if err != nil {
		return nil, err
	}
	if language == "ko" {
		loc := overlay.LocaleByLang("ko")
		result.MainSkill = loc.GemDisplayName(result.MainSkill)
		for i := range result.Skills {
			result.Skills[i].Name = loc.GemDisplayName(result.Skills[i].Name)
		}
		if itemLang == "" {
			itemLang = "ko"
		}
	}
	if loc := overlay.LocaleByLang(itemLang); loc != nil && result.Hovered != nil {
		var english, local overlay.Catalog
		if s.catalog != nil && overlay.LocaleCatalog != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			english, _ = s.catalog.Load(ctx)
			local, _ = overlay.LocaleCatalog(itemLang)
		}
		localizePoBItem(result.Hovered, loc, english, local)
		for _, slot := range result.Slots {
			if slot.Equipped != nil {
				localizePoBItem(slot.Equipped, loc, english, local)
			}
		}
	}
	return result, nil
}

func localizePoBItem(item *pob.ItemDetail, loc *overlay.Locale, english, local overlay.Catalog) {
	item.DisplayName = loc.ItemDisplayName(item.Name)
	item.DisplayBase = loc.ItemDisplayName(item.BaseType)
	for i, mod := range item.Mods {
		item.Mods[i].Display = overlay.LocalModLine(mod.Text, mod.Type, english, local)
	}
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
