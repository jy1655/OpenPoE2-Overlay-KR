package app

import (
	"log"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/overlay"
)

// syncChatShortcuts holds the in-game shortcuts only while the game is the
// active window, so the keys stay free for every other program: the chat
// commands (when switched on) and the one that opens the main panel.
func (s *AppService) syncChatShortcuts() {
	if s.app == nil {
		return
	}
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	s.overlayMu.RLock()
	settings, capture := s.settings.Get(), s.hotkeyCapture
	s.overlayMu.RUnlock()
	var want []overlay.ChatCommand
	panelKey := ""
	if !capture && s.gameActive.Load() {
		if settings.ChatEnabled {
			want = settings.ChatCommands()
		}
		panelKey = settings.PanelHotkey
	}

	for _, key := range s.chatKeys {
		s.unregisterShortcut(key)
	}
	s.chatKeys = nil
	for _, c := range want {
		text := c.Text
		if err := s.registerShortcut(c.Hotkey, func() { go s.sendChatCommand(text) }); err != nil {
			log.Printf("chat shortcut %s: %v", c.Hotkey, err)
			continue
		}
		s.chatKeys = append(s.chatKeys, c.Hotkey)
	}
	if panelKey != "" && s.tray != nil {
		err := s.registerShortcut(panelKey, func() { application.InvokeAsync(s.showPanel) })
		if err != nil {
			log.Printf("panel shortcut %s: %v", panelKey, err)
		} else {
			s.chatKeys = append(s.chatKeys, panelKey)
		}
	}
}

// setGameActive follows the foreground window. The shortcuts change only
// when the game gains or loses it; while the game is in front, its chat log
// is followed for the player who whispered last ({last}).
func (s *AppService) setGameActive(active bool, hwnd uintptr) {
	if active {
		edition, admin := overlay.GameEdition(hwnd)
		s.overlayMu.Lock()
		changed := s.applyEditionLocked(edition)
		s.overlayMu.Unlock()
		if changed {
			s.editionChanged()
		}
		if pid := overlay.WindowPID(hwnd); admin && pid != s.adminWarnedPID && s.notify != nil {
			s.adminWarnedPID = pid
			s.notify("game-integrity", "OpenPoE2 Overlay KR", "게임 단축키와 아이템 복사를 사용하려면 OpenPoE2 Overlay KR을 관리자 권한으로 실행하세요.")
		}
		path := overlay.GameLogPath(hwnd)
		if path != "" {
			// Kept for the filter explanation's area level (LastArea).
			s.gameLog.Store(path)
		}
		// The trade history also reads it (when the game started, whether
		// the merchant spoke), and so does the Expedition history behind the
		// price check (which map the player is in).
		st := s.settings.Get()
		on := st.ChatEnabled || st.TradeHistory || st.Enabled || st.TradeWhispers.Enabled
		if on && path != "" {
			s.whispers.Follow(path)
		}
	}
	if s.gameActive.Swap(active) != active {
		s.syncChatShortcuts()
		if active {
			s.campaignGuide.placeCampaign()
		}
	}
	// The boxes stay while one of the app's own windows over the game is in
	// front: hidden for the price check and shown again as the game came
	// back, a box shown at the moment the next price check opened took the
	// focus from it, which closed it.
	s.followBoxFocus(active, hwnd)
}

// sendChatCommand types a line into the game's chat through the clipboard,
// as the trade tools do, and puts the player's clipboard back afterwards.
// A line naming the last whisperer is not sent while nobody has whispered.
func (s *AppService) sendChatCommand(text string) {
	if !overlay.IsGameWindow(overlay.ForegroundWindow()) {
		return
	}
	if strings.Contains(text, overlay.LastWhisperer) {
		last := s.whispers.Last()
		if last == "" {
			log.Printf("chat command %q: nobody has whispered yet", text)
			return
		}
		text = strings.ReplaceAll(text, overlay.LastWhisperer, last)
	}
	// Until the clipboard is given back: an item copied meanwhile would be
	// taken for the text put back, or the other way round.
	s.copying.Lock()
	defer s.copying.Unlock()
	if !overlay.IsGameWindow(overlay.ForegroundWindow()) {
		return // left while waiting for the clipboard
	}
	previous, hadText := s.app.Clipboard.Text()
	if !s.app.Clipboard.SetText(text) {
		return
	}
	overlay.PasteChatLine()
	time.Sleep(400 * time.Millisecond)
	if now, ok := s.app.Clipboard.Text(); ok && now == text && hadText {
		s.app.Clipboard.SetText(previous)
	}
}

func (s *AppService) subscribeChat(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if old.ChatEnabled != next.ChatEnabled || old.PanelHotkey != next.PanelHotkey || !slices.Equal(old.Commands, next.Commands) {
			s.syncChatShortcuts()
		}
	})
}
