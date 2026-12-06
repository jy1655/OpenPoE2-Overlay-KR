//go:build windows

package overlay

import (
	"log"
	"sync"
	"time"
	"unsafe"
)

var (
	procGetLayeredWindowAttributes = user32.NewProc("GetLayeredWindowAttributes")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procIsWindow                   = user32.NewProc("IsWindow")
)

const (
	gwlExStyle  = ^uintptr(19) // -20
	wsExLayered = 0x00080000
	swHide      = 0
	swShowNA    = 8 // SW_SHOWNA: shown as it stands, not activated
)

// seeThrough keeps the boxes laid over the game see-through.
//
// Such a window is layered and click-through, and shows only what its page
// draws: nothing has set layered attributes on it, so Windows presents none
// of the window's own surface. When the scale of its screen changes (another
// resolution with another scale, or the window moved to a screen of another
// scale), the window framework sets layered attributes on it; from then on
// Windows presents the window's surface, a white sheet under the page, and
// hiding, showing, moving or resizing the window does not undo it. Clearing
// the layered style and setting it again does, done while the window is
// hidden.
var seeThrough struct {
	mu      sync.Mutex
	windows map[uintptr]bool
	watch   sync.Once
}

// KeepSeeThrough puts hwnd back as a see-through box if layered attributes
// were set on it, and looks at it again every few seconds from then on. It
// reports whether the window had to be put back.
func KeepSeeThrough(hwnd uintptr) bool {
	if hwnd == 0 || !layered(hwnd) {
		return false
	}
	seeThrough.mu.Lock()
	defer seeThrough.mu.Unlock()
	if seeThrough.windows == nil {
		seeThrough.windows = map[uintptr]bool{}
	}
	seeThrough.windows[hwnd] = true
	seeThrough.watch.Do(func() { go watchSeeThrough() })
	return restoreSeeThrough(hwnd)
}

// watchSeeThrough looks at the known boxes every two seconds: the scale can
// change under a box that is not being moved.
func watchSeeThrough() {
	for range time.Tick(2 * time.Second) {
		seeThrough.mu.Lock()
		for hwnd := range seeThrough.windows {
			if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
				delete(seeThrough.windows, hwnd)
				continue
			}
			restoreSeeThrough(hwnd)
		}
		seeThrough.mu.Unlock()
	}
}

func layered(hwnd uintptr) bool {
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	return ex&wsExLayered != 0
}

// attributesSet tells whether layered attributes were set on hwnd.
func attributesSet(hwnd uintptr) bool {
	var key, flags uint32
	var alpha byte
	ok, _, _ := procGetLayeredWindowAttributes.Call(hwnd, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags)))
	return ok != 0
}

// restoreSeeThrough clears the layered attributes of hwnd, if any are set:
// the layered style off and on again, the window hidden meanwhile (it does
// not take while the window shows).
func restoreSeeThrough(hwnd uintptr) bool {
	if !layered(hwnd) || !attributesSet(hwnd) {
		return false
	}
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	shown := visible != 0
	if shown {
		procShowWindow.Call(hwnd, swHide)
	}
	const frame = swpNoMove | swpNoSize | swpNoZOrder | swpNoActivate | swpFrameChange
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex&^wsExLayered)
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, frame)
	procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex)
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, frame)
	if shown {
		procShowWindow.Call(hwnd, swShowNA)
	}
	log.Printf("overlay: window %#x made see-through again (shown %v)", hwnd, shown)
	return true
}
