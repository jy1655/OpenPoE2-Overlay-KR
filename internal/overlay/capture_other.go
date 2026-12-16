//go:build !windows

package overlay

import (
	"errors"
	"image"
)

func CopyItem(func() bool) bool                                      { return false }
func EscapeDown() bool                                               { return false }
func AltDown() bool                                                  { return false }
func CopyUnderAlt(func() bool) bool                                  { return false }
func ClipboardSequence() uint32                                      { return 0 }
func CopyAdvancedItem(bool, func() bool) (release func(), sent bool) { return func() {}, false }
func CursorPosition() (int, int, bool)                               { return 0, 0, false }
func CaptureGameClient() (*image.RGBA, image.Rectangle, error) {
	return nil, image.Rectangle{}, errors.New("screen reading is only supported on Windows")
}
func CaptureScreenRect(image.Rectangle, bool) (*image.RGBA, error) {
	return nil, errors.New("screen reading is only supported on Windows")
}
func MoveCursor(int, int) bool              { return false }
func MouseButtonDown() bool                 { return false }
func ExcludeFromCapture(uintptr, bool) bool { return false }
func ReadGameText() ([]OcrLine, int, int, error) {
	return nil, 0, 0, errors.New("screen text reading is only supported on Windows")
}
func ReadEnglishImage(*image.RGBA) ([]OcrLine, error) {
	return nil, errors.New("english-ocr-unavailable")
}
func StashTitle(*image.RGBA, string) bool { return false }
func recognizeRGBA(*image.RGBA) ([]OcrLine, error) {
	return nil, errors.New("screen text reading is only supported on Windows")
}
func PasteChatLine() {}
func ReadGamePanels(uintptr, []string) (GamePanels, image.Rectangle, error) {
	return GamePanels{}, image.Rectangle{}, errors.New("screen text reading is only supported on Windows")
}
func ClickOrEscape() bool { return false }

func WatchPanelDismiss(uintptr, func(PanelDismissal)) (func(), error) {
	return nil, errors.New("game input observation is only supported on Windows")
}

// SetOCRLanguage has no recognizer to set off Windows.
func SetOCRLanguage(string) {}

// OCRLanguageInstalled is false: there is no recognizer off Windows.
func OCRLanguageInstalled(string) bool { return false }

func LeftButtonDown() bool { return false }
