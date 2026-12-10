package overlay

import (
	"syscall"
	"unsafe"
)

type windowPos struct {
	hwnd, after         uintptr
	x, y, width, height int32
	flags               uint32
}

// SetPassivePrice and WatchMovement run on the window's message thread.
func SetPassivePrice(hwnd uintptr, passive bool) {
	if hwnd == 0 {
		return
	}
	confineMu.Lock()
	c := confines[hwnd]
	confineMu.Unlock()
	if c == nil || c.passive == passive {
		return
	}
	c.passive = passive
	const noActivate = 0x08000000 // WS_EX_NOACTIVATE
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	if passive {
		style |= noActivate
	} else {
		style &^= noActivate
	}
	procSetWindowLongPtrW.Call(hwnd, gwlExStyle, style)
}

// ShowPriceInactive shows the positioned native container without activation.
// The following Wails Show restores its WebView2 controller (hidden separately).
func ShowPriceInactive(hwnd uintptr) {
	if hwnd != 0 {
		procShowWindow.Call(hwnd, swShowNA)
	}
}

var (
	moduleHandle                 = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")
	setHook                      = user32.NewProc("SetWindowsHookExW")
	removeHook                   = user32.NewProc("UnhookWindowsHookEx")
	nextHook                     = user32.NewProc("CallNextHookEx")
	postMessage                  = user32.NewProc("PostMessageW")
	movementProc                 = syscall.NewCallback(onMovement)
	movementHook, movementWindow uintptr
)

func WatchMovement(hwnd uintptr, on bool) error {
	if !on || hwnd == 0 {
		movementWindow = 0
		if movementHook != 0 {
			if ok, _, err := removeHook.Call(movementHook); ok == 0 {
				return err
			}
			movementHook = 0
		}
		return nil
	}
	if movementHook == 0 {
		module, _, _ := moduleHandle.Call(0)
		handle, _, err := setHook.Call(13, movementProc, module, 0) // WH_KEYBOARD_LL
		if handle == 0 {
			return err
		}
		movementHook = handle
	}
	movementWindow = hwnd
	return nil
}

func onMovement(code, msg, data uintptr) uintptr {
	if code == 0 && (msg == 0x100 || msg == 0x104) && movementWindow != 0 {
		key := *(*uint32)(unsafe.Pointer(data))
		switch key {
		case 'W', 'A', 'S', 'D':
			if fg := ForegroundWindow(); fg == movementWindow || IsGameWindow(fg) {
				postMessage.Call(movementWindow, 0x10, 0, 0) // WM_CLOSE, handled as Hide
				movementWindow = 0
			}
		}
	}
	result, _, _ := nextHook.Call(0, code, msg, data)
	return result
}
