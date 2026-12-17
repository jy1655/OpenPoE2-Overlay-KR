//go:build !windows

package overlay

import (
	"errors"
	"image"
	"time"
)

// noIO has no game to send keys to.
type noIO struct{}

var osIO gameIO = noIO{}

func (noIO) foreground() uintptr                               { return 0 }
func (noIO) activate(uintptr)                                  {}
func (noIO) keyDown(uintptr) bool                              { return false }
func (noIO) key(uintptr, bool)                                 {}
func (noIO) send([]keyStep) bool                               { return false }
func (noIO) sequence() uint32                                  { return 0 }
func (noIO) readText() (string, uint32, bool)                  { return "", 0, false }
func (noIO) replaceText(string, uint32) (string, uint32, bool) { return "", 0, false }
func (noIO) now() time.Time                                    { return time.Now() }
func (noIO) sleep(d time.Duration)                             { time.Sleep(d) }

func WriteClipboard(string) bool       { return false }
func EscapeDown() bool                 { return false }
func CursorPosition() (int, int, bool) { return 0, 0, false }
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
