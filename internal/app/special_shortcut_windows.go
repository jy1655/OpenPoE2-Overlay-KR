package app

import (
	"fmt"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Wails does not map CapsLock or Insert to Windows virtual keys. Register
// those combinations on the panel HWND; the panel lives until process exit.
// Only the UI thread accesses these callbacks, including the WndProc below.
var specialCallbacks = map[int]func(){}
var specialOwner uintptr
var controls = syscall.NewLazyDLL("comctl32.dll")
var setSubclass = controls.NewProc("SetWindowSubclass")
var defaultSubclass = controls.NewProc("DefSubclassProc")
var specialProc = syscall.NewCallback(func(hwnd, msg, wp, lp, id, ref uintptr) uintptr {
	if msg == w32.WM_HOTKEY {
		if fn := specialCallbacks[int(wp)]; fn != nil {
			go fn()
			return 0
		}
	}
	result, _, _ := defaultSubclass.Call(hwnd, msg, wp, lp)
	return result
})

func specialKey(key string) (id int, mods, vk uint, ok bool) {
	parts := strings.Split(strings.ToLower(key), "+")
	switch parts[len(parts)-1] {
	case "capslock":
		vk = 0x14
	case "insert":
		vk = 0x2d
	default:
		return
	}
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "alt":
			mods |= 1
		case "ctrl":
			mods |= 2
		case "shift":
			mods |= 4
		case "super":
			mods |= 8
		default:
			return
		}
	}
	return 0x4000 + int(vk)*16 + int(mods), mods | w32.MOD_NOREPEAT, vk, true
}

func (s *AppService) registerShortcut(key string, fn func()) error {
	id, mods, vk, special := specialKey(key)
	if !special {
		return s.app.GlobalShortcut.Register(key, fn)
	}
	return application.InvokeSyncWithError(func() error {
		hwnd := uintptr(s.panel.NativeWindow())
		if hwnd != 0 && specialOwner != hwnd {
			if ok, _, err := setSubclass.Call(hwnd, specialProc, 1, 0); ok == 0 {
				return err
			}
			specialOwner = hwnd
		}
		if hwnd == 0 || specialCallbacks[id] != nil || !w32.RegisterHotKey(w32.HWND(hwnd), id, mods, vk) {
			return fmt.Errorf("cannot register %s", key)
		}
		specialCallbacks[id] = fn
		return nil
	})
}
func (s *AppService) unregisterShortcut(key string) {
	id, _, _, special := specialKey(key)
	if !special {
		if s.app.GlobalShortcut.IsRegistered(key) {
			_ = s.app.GlobalShortcut.Unregister(key)
		}
		return
	}
	application.InvokeSync(func() {
		if specialCallbacks[id] != nil && w32.UnregisterHotKey(w32.HWND(specialOwner), id) {
			delete(specialCallbacks, id)
		}
	})
}
