package app

import (
	"image"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"poe2filter/internal/overlay"
)

const noActivate = 0x08000000 | 0x80 | 0x8                           // NOACTIVATE, TOOLWINDOW, TOPMOST
const transparentStyle = noActivate | 0x00080000 | 0x00010000 | 0x20 // LAYERED, CONTROLPARENT, TRANSPARENT

func (s *AppService) createBoxes(app *application.App) {
	s.boxes = map[string]*gameBox{}
	for _, def := range boxDefinitions() {
		url := "/?view=" + def.view
		if def.view == "sale-cell" {
			url = "/sale-cell.html"
		}
		b := s.newBox(app, def, def.view, url, false)
		if def.grip {
			g := boxDefinition{view: "grip", title: "Grip", width: gripWidth, height: gripHeight, style: interactive}
			b.grip = s.newBox(app, g, "grip-"+def.name, "/?view=grip&box="+def.name, true)
		}
		s.boxes[def.name] = b
	}
}

func (s *AppService) newBox(app *application.App, d boxDefinition, name, url string, grip bool) *gameBox {
	opts := application.WebviewWindowOptions{Name: name, URL: url, Title: "OpenPoE2 Overlay KR", Width: d.width, Height: d.height, Frameless: true, AlwaysOnTop: true, Hidden: true, Windows: application.WindowsWindow{HiddenOnTaskbar: true}}
	if d.title != "" {
		opts.Title += " · " + d.title
	}
	if d.style == focused {
		opts.BackgroundColour = s.uiThemeBackground()
	} else {
		opts.DisableResize = true
		opts.BackgroundType = application.BackgroundTypeTransparent
		opts.BackgroundColour = application.NewRGBA(0, 0, 0, 0)
		if d.style == clickThrough {
			opts.IgnoreMouseEvents = true
			opts.Windows.ExStyle = transparentStyle
		} else {
			opts.InitialPosition, opts.X, opts.Y = application.WindowXY, -20000, -20000
			opts.Windows.ExStyle = noActivate
		}
	}
	w := app.Window.NewWithOptions(opts)
	b := &gameBox{def: d, window: &nativeBox{w: w, grip: grip, style: d.style, positionFocused: s.positionOverlayWindow}, client: overlay.GameClient}
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { b.Hide(); e.Cancel() })
	return b
}

// boxWindow translates physical screen pixels and focus policy to Wails/Win32.
type boxWindow interface {
	id() uintptr
	bounds() (image.Rectangle, bool)
	visible() bool
	display(image.Rectangle, bool)
	hide()
	mouseThrough(bool)
	exclude(bool) bool
	moveDrag(image.Rectangle)
}

type nativeBox struct {
	w               application.Window
	grip, ready, on bool
	style           boxStyle
	positionFocused func(application.Window)
}

func (n *nativeBox) id() uintptr                     { return uintptr(n.w.NativeWindow()) }
func (n *nativeBox) bounds() (image.Rectangle, bool) { return overlay.WindowRect(n.id()) }
func (n *nativeBox) visible() bool {
	if n.grip {
		return n.on
	}
	return n.w.IsVisible()
}
func (n *nativeBox) display(r image.Rectangle, returnFocus bool) {
	hwnd := n.id()
	if n.style == focused {
		if r.Empty() {
			n.positionFocused(n.w)
		} else {
			overlay.MoveTo(hwnd, r)
		}
		n.w.Show()
		if r.Empty() {
			n.w.Focus()
		}
		return
	}
	if n.grip {
		if n.on {
			overlay.MoveTo(hwnd, r)
			return
		}
		if !n.ready {
			overlay.Popup(hwnd)
			overlay.MoveTo(hwnd, r)
			n.w.Show()
			n.ready = true
		}
		overlay.Popup(hwnd)
		overlay.ShowOver(hwnd, r)
		n.on = true
	} else {
		visible := n.w.IsVisible()
		overlay.MoveTo(hwnd, r)
		if !visible {
			// Already visible when Wails shows it, the window is not made active.
			overlay.ShowQuietly(hwnd)
			n.w.Show()
			overlay.ShowOver(hwnd, r)
		}
	}
	if returnFocus && overlay.ForegroundWindow() == hwnd {
		overlay.AimAtGame().Focus()
	}
}
func (n *nativeBox) hide() {
	if n.grip {
		if n.on {
			overlay.ShowOver(n.id(), gripAway)
			n.on = false
		}
		return
	}
	n.w.Hide()
}
func (n *nativeBox) mouseThrough(on bool)       { n.w.SetIgnoreMouseEvents(on) }
func (n *nativeBox) exclude(on bool) bool       { return overlay.ExcludeFromCapture(n.id(), on) }
func (n *nativeBox) moveDrag(r image.Rectangle) { overlay.ShowOver(n.id(), r) }
