//go:build windows

package overlay

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procEmptyClipboard    = user32.NewProc("EmptyClipboard")
	procGetClipboardData  = user32.NewProc("GetClipboardData")
	procSetClipboardData  = user32.NewProc("SetClipboardData")
	procGlobalAlloc       = kernel32.NewProc("GlobalAlloc")
	procGlobalFree        = kernel32.NewProc("GlobalFree")
	procGlobalLock        = kernel32.NewProc("GlobalLock")
	procGlobalUnlock      = kernel32.NewProc("GlobalUnlock")
	procGlobalSize        = kernel32.NewProc("GlobalSize")
	procRtlMoveMemoryClip = kernel32.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// clipboardMu keeps the app's own threads apart: Windows lets a second one of
// the same process open a clipboard that is open.
var clipboardMu sync.Mutex

// openClipboard opens the clipboard, trying for wait while another program has
// it, and returns what closes it. The thread stays the same in between:
// Windows ties the open clipboard to it.
func openClipboard(wait time.Duration) (done func(), ok bool) {
	runtime.LockOSThread()
	for deadline := time.Now().Add(wait); ; time.Sleep(2 * time.Millisecond) {
		if clipboardMu.TryLock() {
			if r, _, _ := procOpenClipboard.Call(0); r != 0 {
				return func() { procCloseClipboard.Call(); clipboardMu.Unlock(); runtime.UnlockOSThread() }, true
			}
			clipboardMu.Unlock()
		}
		if !time.Now().Before(deadline) {
			runtime.UnlockOSThread()
			return nil, false
		}
	}
}

// clipboardText is the text of the open clipboard, "" when it has none.
func clipboardText() string {
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	size, _, _ := procGlobalSize.Call(h)
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 || size < 2 {
		return ""
	}
	defer procGlobalUnlock.Call(h)
	text := make([]uint16, size/2)
	procRtlMoveMemoryClip.Call(uintptr(unsafe.Pointer(&text[0])), p, uintptr(len(text)*2))
	return syscall.UTF16ToString(text)
}

// setClipboardText puts text on the open clipboard in place of what it holds.
func setClipboardText(text string) bool {
	data, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	size := uintptr(len(data) * 2)
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if h == 0 {
		return false
	}
	if p, _, _ := procGlobalLock.Call(h); p != 0 {
		procRtlMoveMemoryClip.Call(p, uintptr(unsafe.Pointer(&data[0])), size)
		procGlobalUnlock.Call(h)
		if r, _, _ := procEmptyClipboard.Call(); r != 0 {
			if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r != 0 {
				return true // the memory is the clipboard's now
			}
		}
	}
	procGlobalFree.Call(h)
	return false
}

// WriteClipboard puts text on the clipboard for the player.
func WriteClipboard(text string) bool {
	done, ok := openClipboard(time.Second)
	if !ok {
		return false
	}
	defer done()
	return setClipboardText(text)
}

func (windowsIO) readText() (string, uint32, bool) {
	done, ok := openClipboard(50 * time.Millisecond)
	if !ok {
		return "", 0, false
	}
	defer done()
	return clipboardText(), windowsIO{}.sequence(), true
}

func (windowsIO) replaceText(text string, seq uint32) (before string, now uint32, ok bool) {
	done, ok := openClipboard(time.Second)
	if !ok {
		return "", 0, false
	}
	if (windowsIO{}).sequence() != seq {
		done()
		return "", 0, false
	}
	before = clipboardText()
	ok = setClipboardText(text)
	// Closing counts too: Windows adds the other text formats then.
	done()
	return before, windowsIO{}.sequence(), ok
}
