package app

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Only the window operations used for settings navigation are implemented here.
type navigationWindow struct {
	application.Window
	visible bool
	focuses int
	section string
}

func (w *navigationWindow) Show() application.Window            { w.visible = true; return w }
func (w *navigationWindow) Hide() application.Window            { w.visible = false; return w }
func (w *navigationWindow) IsVisible() bool                     { return w.visible }
func (w *navigationWindow) Focus()                              { w.focuses++ }
func (w *navigationWindow) UnMinimise()                         {}
func (w *navigationWindow) SetSize(int, int) application.Window { return w }
func (w *navigationWindow) EmitEvent(name string, args ...any) bool {
	if name == "settings-section" {
		w.section = args[0].(string)
	}
	return true
}

func TestSettingsReturnsToCurrentVisitOrigin(t *testing.T) {
	panel, settings := &navigationWindow{visible: true}, &navigationWindow{}
	market, tracker := &navigationWindow{visible: true}, &navigationWindow{visible: true}
	tray := new(application.SystemTray).AttachWindow(panel)
	s := AppService{panel: panel, tray: tray, settingsWindow: settings, marketWindow: market}

	s.openSettings(panel, "")
	if panel.visible || !settings.visible {
		t.Fatal("settings should replace the panel")
	}
	s.leaveSettings(true)
	if settings.visible || !panel.visible || panel.focuses != 1 {
		t.Fatal("return should show and focus the panel")
	}
	s.openSettings(market, "account")
	if market.visible || !settings.visible || settings.section != "account" {
		t.Fatal("the always-on-top market must give way to account settings")
	}
	s.openSettings(settings, "patchNotes")
	s.leaveSettings(true)
	if !market.visible || market.focuses != 1 || panel.visible || settings.visible {
		t.Fatal("a link within settings must preserve the original market window")
	}
	s.leaveSettings(true)
	if panel.visible || market.focuses != 1 {
		t.Fatal("repeated return after settings was hidden opened a window")
	}
	s.openSettings(tracker, "")
	s.leaveSettings(true)
	if tracker.focuses != 1 || panel.visible {
		t.Fatal("a new visit from the tracker should focus the tracker")
	}
	s.openSettings(tracker, "")
	tracker.Hide()
	s.leaveSettings(true)
	if !panel.visible || tracker.visible {
		t.Fatal("if the tracker was closed separately, return should open the panel")
	}
	s.openSettings(nil, "")
	s.leaveSettings(false)
	if panel.visible {
		t.Fatal("closing standalone settings should leave the panel hidden")
	}
	s.openSettings(nil, "")
	s.leaveSettings(true)
	if !panel.visible {
		t.Fatal("return from standalone settings should open the panel")
	}
	s.openSettings(market, "")
	s.leaveSettings(false)
	if !market.visible || panel.visible {
		t.Fatal("ordinary close should reveal the market put away by settings")
	}
}
