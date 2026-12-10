package app

import (
	"errors"
	"image"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
)

// Cheat sheets over the game: the sheet shortcut (Alt+C) shows the first
// of the sheets the player picked, the next press the next one, and after
// the last it hides them. The box lets clicks through to the game and is
// moved by its grip, like the other boxes; its size follows SheetScale.

// The sheet box's size in page pixels at 100%.
const (
	sheetWidth  = 420
	sheetHeight = 540
)

type sheetState struct {
	once  sync.Once
	store *overlay.SheetStore
	// shown is one more than the index in SheetIDs of the sheet showing
	// (0: none), so the zero value shows none.
	shown  atomic.Int32
	window application.Window
}

func (s *AppService) sheetStore() *overlay.SheetStore {
	s.sheets.once.Do(func() {
		s.sheets.store = overlay.NewSheetStore(filepath.Join(s.meta.DataDir, "cheatsheets"))
	})
	return s.sheets.store
}

// CheatSheetView is what the sheet box shows: the sheet's id (a builtin
// one, or the player's), with the player's sheet when it is one.
type CheatSheetView struct {
	ID    string              `json:"id"`
	Sheet *overlay.CheatSheet `json:"sheet,omitempty"`
	Scale int                 `json:"scale"`
	// Index and Count place the sheet among the ones the shortcut steps
	// through ("2 / 3").
	Index int `json:"index"`
	Count int `json:"count"`
}

// CurrentCheatSheet returns the sheet showing ("" id when none).
func (s *AppService) CurrentCheatSheet() CheatSheetView {
	st := s.GetOverlaySettings()
	i := int(s.sheets.shown.Load()) - 1
	v := CheatSheetView{Scale: st.SheetScale, Index: i, Count: len(st.SheetIDs)}
	if i < 0 || i >= len(st.SheetIDs) {
		v.Index = -1
		return v
	}
	v.ID = st.SheetIDs[i]
	if !slices.Contains(overlay.BuiltinSheets, v.ID) {
		list, _ := s.sheetStore().List()
		if j := slices.IndexFunc(list, func(c overlay.CheatSheet) bool { return c.ID == v.ID }); j >= 0 {
			v.Sheet = &list[j]
		}
	}
	return v
}

// stepCheatSheet shows the next picked sheet, or hides the box after the
// last.
func (s *AppService) stepCheatSheet() {
	n := int32(len(s.GetOverlaySettings().SheetIDs))
	next := s.sheets.shown.Load() + 1
	if next > n {
		next = 0
	}
	s.sheets.shown.Store(next)
	s.cheatSheetChanged()
}

// ShowCheatSheet shows the sheet at index i of the picked ones (-1 hides).
func (s *AppService) ShowCheatSheet(i int) {
	if i >= len(s.GetOverlaySettings().SheetIDs) {
		i = -1
	}
	s.sheets.shown.Store(int32(max(i, -1) + 1))
	s.cheatSheetChanged()
}

func (s *AppService) cheatSheetChanged() {
	if s.app != nil {
		s.app.Event.Emit("cheatsheet", s.CurrentCheatSheet())
	}
	s.syncCheatSheet()
}

// syncCheatSheet shows the box over the game while a sheet is picked to
// show and the game (or one of the app's windows over it) is in front.
func (s *AppService) syncCheatSheet() {
	defer s.syncGrip("sheet")
	w := s.sheets.window
	if w == nil || s.boxMoving("sheet") {
		return
	}
	st := s.GetOverlaySettings()
	i := int(s.sheets.shown.Load()) - 1
	if !st.Enabled || i < 0 || i >= len(st.SheetIDs) || !s.boxesShown.Load() {
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	client, ok := overlay.GameClient()
	if !ok {
		return
	}
	showOver(w, s.cheatSheetRect(client))
	giveFocusBack(w)
}

// cheatSheetRect is the box's place in client for the current settings.
func (s *AppService) cheatSheetRect(client image.Rectangle) image.Rectangle {
	st := s.GetOverlaySettings()
	dpi := 1.0
	if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
		dpi = float64(screen.ScaleFactor)
	}
	scale := float64(st.SheetScale) / 100
	w, h := int(sheetWidth*scale), int(sheetHeight*scale)
	return boxRect(client, st.SheetCorner, st.SheetX, st.SheetY, dpi, min(w, client.Dx()), min(h, client.Dy()))
}

// CheatSheets lists the player's own sheets.
func (s *AppService) CheatSheets() ([]overlay.CheatSheet, error) {
	return s.sheetStore().List()
}

// SaveCheatSheetText adds a text sheet (id "") or changes one.
func (s *AppService) SaveCheatSheetText(id, name, text string) (overlay.CheatSheet, error) {
	c, err := s.sheetStore().SaveText(id, name, text)
	if err != nil {
		return c, sheetError(err)
	}
	s.cheatSheetChanged()
	return c, nil
}

// AddCheatSheetImage asks for an image file and copies it in as a new
// sheet; a cancelled dialog returns an empty sheet.
func (s *AppService) AddCheatSheetImage(name string) (overlay.CheatSheet, error) {
	path, err := s.pickFile("Image", "*.png;*.jpg;*.jpeg;*.webp;*.gif")
	if err != nil || path == "" {
		return overlay.CheatSheet{}, err
	}
	c, err := s.sheetStore().AddImage(name, path)
	return c, sheetError(err)
}

// DeleteCheatSheet removes one of the player's sheets and takes it out of
// the picked ones.
func (s *AppService) DeleteCheatSheet(id string) error {
	if err := s.sheetStore().Delete(id); err != nil {
		return err
	}
	st := s.GetOverlaySettings()
	if slices.Contains(st.SheetIDs, id) {
		st.SheetIDs = slices.DeleteFunc(slices.Clone(st.SheetIDs), func(x string) bool { return x == id })
		s.sheets.shown.Store(0)
		if _, err := s.SaveOverlaySettings(st); err != nil {
			return err
		}
	}
	s.cheatSheetChanged()
	return nil
}

// CheatSheetImage returns a sheet's image as a data URL.
func (s *AppService) CheatSheetImage(id string) (string, error) {
	url, err := s.sheetStore().ImageDataURL(id)
	return url, sheetError(err)
}

func sheetError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, overlay.ErrSheetImageType):
		return errors.New(i18n.T("sheet.errType"))
	case errors.Is(err, overlay.ErrSheetImageSize):
		return errors.New(i18n.T("sheet.errSize"))
	case errors.Is(err, overlay.ErrSheetTooMany):
		return errors.New(i18n.T("sheet.errMany"))
	}
	return err
}
