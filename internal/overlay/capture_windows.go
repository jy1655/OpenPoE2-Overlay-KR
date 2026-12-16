//go:build windows

package overlay

import (
	"slices"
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
	vkMenu       = 0x12
	vkControl    = 0x11
	vkC          = 0x43
	vkShift      = 0x10
	vkReturn     = 0x0D
	vkA          = 0x41
	vkV          = 0x56
	vkLeftShift  = 0xA0
	vkRightShift = 0xA1
	vkLeftAlt    = 0xA4
	vkRightAlt   = 0xA5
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

// altSettle is how long the game is given between an Alt pressed here and
// the copy keys: it draws the item's advanced text first. altGone is the same
// for an Alt that has come up, and altRelease how long the player is given to
// let the shortcut go before its Alt is lifted here.
const (
	altSettle  = 90 * time.Millisecond
	altGone    = 60 * time.Millisecond
	altRelease = 250 * time.Millisecond
	// altJoin is the wait before a copy under the player's own Alt, pressed a
	// moment before the shortcut's key.
	altJoin = 25 * time.Millisecond
)

// EscapeDown reports whether Escape is held down now.
func EscapeDown() bool { return keyDown(0x1B) }

// AltDown reports whether Alt is down, the player's or one pressed here.
func AltDown() bool { return keyDown(vkMenu) }

// The copies below wait for keys and for the game to draw, and much can happen
// meanwhile: ready is asked right before the copy keys go out, and when it says
// no they do not.

// CopyUnderAlt asks for the hovered item's advanced text under the Alt the
// player is holding for the shortcut, so the game sees no second Alt and its
// tooltip does not flicker. It reports whether the keys were sent: not once
// that Alt is up, nor with Shift down, which makes them another shortcut.
func CopyUnderAlt(ready func() bool) bool {
	alone := func() bool { return AltDown() && !keyDown(vkShift) }
	if !alone() {
		return false
	}
	time.Sleep(altJoin)
	if !alone() || !ready() {
		return false
	}
	pressCopy()
	return true
}

// CopyItem asks the game for the hovered item's plain text (Ctrl+C) and
// reports whether the keys were sent. With Alt down the game copies no
// currency at all, so the shortcut's own Alt has to be up first. Without it
// the text is there within a few milliseconds.
func CopyItem(ready func() bool) bool {
	held := AltDown()
	letGo(vkLeftAlt, vkRightAlt, vkLeftShift, vkRightShift)
	if held {
		time.Sleep(altGone)
	}
	if !ready() {
		return false
	}
	pressCopy()
	return true
}

// letGo waits a moment for the player to let the keys go, then lifts those
// still down. Left and right are told apart: lifting one leaves the other.
func letGo(keys ...uintptr) {
	deadline := time.Now().Add(altRelease)
	for slices.ContainsFunc(keys, keyDown) && time.Now().Before(deadline) {
		time.Sleep(4 * time.Millisecond)
	}
	for _, vk := range keys {
		if keyDown(vk) {
			keyEvent(vk, true)
		}
	}
}

// CopyAdvancedItem asks the game for the hovered item's text with its
// modifiers' tiers and ranges (Ctrl+Alt+C) and reports whether the keys were
// sent. They go out under the player's own Alt when that is still down;
// otherwise, and when the game only just got the focus and never saw that Alt
// (refocused), the left Alt is pressed here. release lifts an Alt pressed
// here, once the text has arrived; it is always safe to call.
func CopyAdvancedItem(refocused bool, ready func() bool) (release func(), sent bool) {
	if !refocused && CopyUnderAlt(ready) {
		return func() {}, true
	}
	letGo(vkLeftShift, vkRightShift)
	if !ready() {
		return func() {}, false
	}
	// Lifted again whatever the player's own Alt does meanwhile: one that
	// stayed down would be stuck once the player let go.
	release = func() { keyEvent(vkLeftAlt, true) }
	keyEvent(vkLeftAlt, false)
	time.Sleep(altSettle)
	if !ready() {
		return release, false
	}
	pressCopy()
	return release, true
}

func pressCopy() {
	keyEvent(vkControl, false)
	keyEvent(vkC, false)
	time.Sleep(20 * time.Millisecond)
	keyEvent(vkC, true)
	keyEvent(vkControl, true)
}

// ClipboardSequence changes whenever the clipboard does. Reading it does not
// open the clipboard, so it never stands in the way of the game's own copy.
func ClipboardSequence() uint32 {
	n, _, _ := procClipboardSeq.Call()
	return uint32(n)
}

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

func down(vk uintptr) keyInput { return keyInput{typ: inputKeyboard, vk: uint16(vk)} }
func up(vk uintptr) keyInput   { return keyInput{typ: inputKeyboard, vk: uint16(vk), flags: keyeventfUp} }

// PasteChatLine sends the clipboard as one chat line, the way trade tools do:
// Enter opens the chat, Ctrl+A and Ctrl+V replace whatever was typed there,
// Enter sends it. It all goes in one batch, so the chat box is gone before
// the game draws it. The player's own modifiers are let go first, or Enter
// would arrive as Ctrl+Enter.
func PasteChatLine() {
	deadline := time.Now().Add(300 * time.Millisecond)
	for (keyDown(vkMenu) || keyDown(vkControl) || keyDown(vkShift)) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	sendKeys(
		down(vkReturn), up(vkReturn),
		down(vkControl), down(vkA), up(vkA), down(vkV), up(vkV), up(vkControl),
		down(vkReturn), up(vkReturn),
	)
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
