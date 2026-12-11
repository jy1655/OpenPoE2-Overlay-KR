package overlay

import (
	"syscall"
	"unsafe"
)

// Installation, callbacks and removal all run on the window message thread.
// Only the first matching button/key down in the foreground game is delivered.
var (
	panelGame      uintptr
	panelDismiss   func(PanelDismissal)
	panelKeyProc   = syscall.NewCallback(onPanelKey)
	panelMouseProc = syscall.NewCallback(onPanelMouse)
)

func WatchPanelDismiss(hwnd uintptr, dismiss func(PanelDismissal)) (func(), error) {
	module, _, _ := moduleHandle.Call(0)
	key, _, err := setHook.Call(13, panelKeyProc, module, 0) // WH_KEYBOARD_LL
	if key == 0 {
		return nil, err
	}
	mouse, _, err := setHook.Call(14, panelMouseProc, module, 0) // WH_MOUSE_LL
	if mouse == 0 {
		removeHook.Call(key)
		return nil, err
	}
	panelGame, panelDismiss = hwnd, dismiss
	return func() {
		panelDismiss, panelGame = nil, 0
		removeHook.Call(mouse)
		removeHook.Call(key)
	}, nil
}

func onPanelKey(code, msg, data uintptr) uintptr {
	if code == 0 && (msg == 0x100 || msg == 0x104) && panelDismiss != nil && ForegroundWindow() == panelGame {
		ev := (*struct{ VK, Scan, Flags uint32 })(unsafe.Pointer(data))
		if ev.Flags&0x10 == 0 && dismissesPanel(ev.VK) { // LLKHF_INJECTED
			deliverPanelDismiss(PanelDismissal{})
		}
	}
	r, _, _ := nextHook.Call(0, code, msg, data)
	return r
}

func onPanelMouse(code, msg, data uintptr) uintptr {
	switch msg {
	case 0x201, 0x204, 0x207, 0x20b: // left, right, middle and side button down
		if code == 0 && panelDismiss != nil && ForegroundWindow() == panelGame {
			ev := (*struct {
				X, Y             int32
				MouseData, Flags uint32
			})(unsafe.Pointer(data))
			if ev.Flags&1 == 0 { // LLMHF_INJECTED
				input := PanelDismissal{}
				if msg == 0x201 {
					input = PanelDismissal{Left: true, X: int(ev.X), Y: int(ev.Y)}
				}
				deliverPanelDismiss(input)
			}
		}
	}
	r, _, _ := nextHook.Call(0, code, msg, data)
	return r
}

func deliverPanelDismiss(input PanelDismissal) {
	dismiss := panelDismiss
	panelDismiss = nil
	dismiss(input)
}
