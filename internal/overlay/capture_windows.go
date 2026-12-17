//go:build windows

package overlay

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procKeybdEvent    = user32.NewProc("keybd_event")
	procAsyncKey      = user32.NewProc("GetAsyncKeyState")
	procGetCursorPos  = user32.NewProc("GetCursorPos")
	procSendInput     = user32.NewProc("SendInput")
	procMapVirtualKey = user32.NewProc("MapVirtualKeyW")
	procClipboardSeq  = user32.NewProc("GetClipboardSequenceNumber")
)

const (
	keyeventfExt = 0x0001
	keyeventfUp  = 0x0002
	keyStateDown = 0x8000
)

func keyDown(vk uintptr) bool {
	r, _, _ := procAsyncKey.Call(vk)
	return uint16(r)&keyStateDown != 0
}

// keyEvent presses or lets go a key the way a keyboard does, scan code
// included: the game reads the keys it has bindings for (Alt, for an item's
// advanced text) by scan code and takes no notice of a key without one.
func keyEvent(vk uintptr, up bool) {
	flags := uintptr(0)
	if up {
		flags = keyeventfUp
	}
	if vk == vkRightAlt {
		flags |= keyeventfExt
	}
	scan, _, _ := procMapVirtualKey.Call(vk, 0)
	_, _, _ = procKeybdEvent.Call(vk, scan, flags, 0)
}

// EscapeDown reports whether Escape is held down now.
func EscapeDown() bool { return keyDown(0x1B) }

// keyInput is a Windows INPUT record holding a KEYBDINPUT (40 bytes on
// 64-bit Windows: the type, then the union sized by MOUSEINPUT).
type keyInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

const inputKeyboard = 1

// sendKeys hands Windows the whole sequence in one SendInput call, so no
// other input lands in between and the game takes it within one frame.
func sendKeys(steps ...keyInput) bool {
	n, _, _ := procSendInput.Call(uintptr(len(steps)), uintptr(unsafe.Pointer(&steps[0])), unsafe.Sizeof(steps[0]))
	return int(n) == len(steps)
}

// windowsIO is the gameIO of the running system.
type windowsIO struct{}

var osIO gameIO = windowsIO{}

func (windowsIO) foreground() uintptr     { return ForegroundWindow() }
func (windowsIO) activate(hwnd uintptr)   { procSetForegroundWindow.Call(hwnd) }
func (windowsIO) keyDown(vk uintptr) bool { return keyDown(vk) }
func (windowsIO) key(vk uintptr, up bool) { keyEvent(vk, up) }
func (windowsIO) now() time.Time          { return time.Now() }
func (windowsIO) sleep(d time.Duration)   { time.Sleep(d) }

func (windowsIO) send(steps []keyStep) bool {
	in := make([]keyInput, len(steps))
	for i, s := range steps {
		in[i] = keyInput{typ: inputKeyboard, vk: uint16(s.vk)}
		if s.up {
			in[i].flags = keyeventfUp
		}
	}
	return sendKeys(in...)
}

func (windowsIO) sequence() uint32 {
	n, _, _ := procClipboardSeq.Call()
	return uint32(n)
}

type point struct{ X, Y int32 }

func CursorPosition() (int, int, bool) {
	var p point
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y), r != 0
}

// ClickOrEscape reports whether a mouse button or Escape is held down now,
// anywhere: the price labels lay over the game let clicks through, so they
// cannot see a click themselves.
func ClickOrEscape() bool {
	return keyDown(0x01) || keyDown(0x02) || keyDown(0x04) || keyDown(0x1B) // left, right, middle, Escape
}

// LeftButtonDown reports whether the left mouse button is held down now.
func LeftButtonDown() bool { return keyDown(0x01) }
