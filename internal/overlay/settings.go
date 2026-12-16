// Package overlay contains the local state and item parsing used by the
// in-game price-check windows. It deliberately keeps UI preferences outside
// filter profiles: changing a farming profile must not change the user's
// global shortcut or window size.
package overlay

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"

	"poe2filter/internal/i18n"
	"poe2filter/internal/prices"
)

const (
	CloseOnClick    = "click"
	CloseOnMovement = "movement"
	CloseManually   = "manual"
)

// Settings are stored in overlay.json next to config.json.
type Settings struct {
	CloseMode       string      `json:"close_mode"`
	GuideHotkey     string      `json:"guide_hotkey"`
	SellerHotkey    string      `json:"seller_hotkey"`
	MainScale       int         `json:"main_scale"`
	DBHotkey        string      `json:"db_hotkey"`
	LinksHotkey     string      `json:"links_hotkey"`
	CustomLinks     []QuickLink `json:"custom_links"`
	ObserveListings bool        `json:"observe_listings"`
	// ObserveNoticeSeen records that the one-time notice about local
	// collection (on by default) was acknowledged.
	ObserveNoticeSeen bool   `json:"observe_notice_seen"`
	GameEdition       string `json:"game_edition"`
	PoBFolder         string `json:"pob_folder,omitempty"`
	PoBBuild          string `json:"pob_build,omitempty"`
	Enabled           bool   `json:"enabled"`
	Hotkey            string `json:"hotkey"`
	// MarketHotkey opens the full market window with a fresh search.
	MarketHotkey     string `json:"market_hotkey"`
	ScreenshotHotkey string `json:"screenshot_hotkey"`
	CraftHotkey      string `json:"craft_hotkey"`
	// HideHotkey reads the item under the cursor and offers to add it to the
	// loot filter's "hidden by me" list.
	HideHotkey        string `json:"hide_hotkey"`
	QuickFilterHotkey string `json:"quick_filter_hotkey"`
	// ExpeditionHotkey reads Expedition's Runeshape Combinations panel off
	// the screen once and writes each reward's price beside it.
	ExpeditionHotkey string `json:"expedition_hotkey"`
	// ExpeditionManualOnly disables the temporary input listener and reward click history.
	ExpeditionManualOnly bool `json:"expedition_manual_only,omitempty"`
	// RitualHotkey reads the Ritual reward window off the screen once and
	// writes each item's price and its rank for the tribute beside it.
	RitualHotkey string `json:"ritual_hotkey"`
	// PriceStart is what a price check searches for when it opens, by the
	// kind of item (PriceStarts); a kind left out starts as the app decides.
	PriceStart map[string]string `json:"price_start,omitempty"`
	// ChatEnabled turns on Commands: shortcuts that type a line into the
	// game's chat. Like the overlay it sends keys to the game, so it starts
	// off. The keys are taken only while the game is the active window, so
	// they keep working everywhere else (F5 still reloads a browser page).
	ChatEnabled bool          `json:"chat_enabled"`
	Commands    []ChatCommand `json:"chat_commands"`
	AIHotkey    string        `json:"ai_hotkey"`
	AIDelivery  string        `json:"ai_delivery"`
	// PanelHotkey opens the main panel, as a click on the tray icon does.
	// Like the commands it is taken only while the game is the active window.
	PanelHotkey string `json:"panel_hotkey"`
	// HideoutHotkey and DndHotkey were the first two fixed commands; an
	// overlay.json that has them gets them as its first two Commands.
	HideoutHotkey string `json:"hideout_hotkey,omitempty"`
	DndHotkey     string `json:"dnd_hotkey,omitempty"`
	AutoScale     bool   `json:"auto_scale"`
	UIScale       int    `json:"ui_scale"`
	// LiveSound is the game alert sound played when a live search finds a
	// listing ("none" = silent); LiveNotify shows a Windows notification.
	LiveSound  string `json:"live_sound"`
	LiveNotify bool   `json:"live_notify"`
	// OffNoticeHidden and ChatNoticeHidden hide the main panel's "price
	// check is off" and "game commands are off" cards for players who keep
	// them off on purpose.
	OffNoticeHidden  bool `json:"off_notice_hidden,omitempty"`
	ChatNoticeHidden bool `json:"chat_notice_hidden,omitempty"`
	// StartNoticeHidden hides the main panel's "start from a template" card,
	// shown on a new install until a template is picked or the card is
	// dismissed. Always written, so a file without it is from a version
	// before the card existed (see HasStartNotice).
	StartNoticeHidden bool `json:"start_notice_hidden"`
	// TradeHistory follows the account's merchant sales on the trade site
	// (signed in through the browser link). EarningsOverlay shows their
	// totals over the game, at EarningsCorner. Both start off.
	TradeHistory bool `json:"trade_history,omitempty"`
	// TrackerHotkey opens the tracker window, or closes it when open.
	TrackerHotkey string `json:"tracker_hotkey"`
	// ExpeditionUndoHotkey takes back the latest Expedition choice of the
	// current map; ExpeditionResetHotkey forgets all of that map's choices
	// (no key by default: it throws away more than one).
	ExpeditionUndoHotkey  string `json:"expedition_undo_hotkey"`
	ExpeditionResetHotkey string `json:"expedition_reset_hotkey"`
	EarningsOverlay       bool   `json:"earnings_overlay,omitempty"`
	EarningsCorner        string `json:"earnings_corner,omitempty"`
	// EarningsX and EarningsY place the overlay where the player dragged it
	// (EarningsCorner "custom"): its top-left corner as a share of the
	// game's client area, so it stays put at any resolution.
	EarningsX float64 `json:"earnings_x,omitempty"`
	EarningsY float64 `json:"earnings_y,omitempty"`
	// ExpeditionStripHidden keeps the Expedition reward chosen in the
	// current map off the game screen (shown by default, in a small box of
	// its own at ExpeditionCorner, or where the player dragged it:
	// ExpeditionX/Y as with the earnings overlay).
	ExpeditionStripHidden bool `json:"expedition_strip_hidden,omitempty"`
	// ExpeditionStripNames lists the current map's choices in the box too.
	ExpeditionStripNames bool    `json:"expedition_strip_names,omitempty"`
	ExpeditionCorner     string  `json:"expedition_corner,omitempty"`
	ExpeditionX          float64 `json:"expedition_x,omitempty"`
	ExpeditionY          float64 `json:"expedition_y,omitempty"`
	// InventoryScan is how the inventory is read for its currency's worth
	// (InventoryScanModes); off by default. InventoryScanHotkey reads it on
	// demand.
	InventoryScan       string  `json:"inventory_scan,omitempty"`
	InventoryScanHotkey string  `json:"inventory_scan_hotkey"`
	StashAccount        string  `json:"stash_account"`
	StashAmount         int     `json:"stash_amount"`
	StashPriceFallback  bool    `json:"stash_price_fallback"`
	StashCurrency       string  `json:"stash_currency"`
	StashTabs           string  `json:"stash_tabs"`
	StashMinutes        int     `json:"stash_minutes"`
	StashScreenOnly     bool    `json:"stash_screen_only"`
	StashHotkey         string  `json:"stash_hotkey"`
	StashThreshold      float64 `json:"stash_threshold"`
	// LootExp and LootGold also keep what each map brought in experience
	// (read off the experience bar's tooltip, moving the pointer onto it for
	// a moment) and gold (the box under the inventory); both start off.
	LootExp  bool `json:"loot_exp"`
	LootGold bool `json:"loot_gold"`
	// LootBoxHidden keeps the inventory scan's box (what the next map
	// starts from, what the last one brought) off the game; it shows at
	// LootCorner, or where the player dragged it (LootX/Y as with the
	// earnings overlay).
	LootBoxHidden bool    `json:"loot_box_hidden,omitempty"`
	LootCorner    string  `json:"loot_corner,omitempty"`
	LootX         float64 `json:"loot_x,omitempty"`
	LootY         float64 `json:"loot_y,omitempty"`
	// LootBoxFields are the lines the box shows (LootBoxFieldKeys), in
	// that order whatever this one; nil means DefaultLootBoxFields.
	LootBoxFields []string `json:"loot_box_fields"`
	// CampaignBox shows what to watch for in the campaign area the player
	// is in; it starts off. It shows at CampaignCorner, or where the player
	// dragged it (CampaignX/Y as with the earnings overlay).
	CampaignBox    bool    `json:"campaign_box,omitempty"`
	CampaignCorner string  `json:"campaign_corner,omitempty"`
	CampaignX      float64 `json:"campaign_x,omitempty"`
	CampaignY      float64 `json:"campaign_y,omitempty"`
	// CampaignLayout shows the area's layout pictures in the campaign box,
	// for areas that have them; it starts off.
	CampaignLayout bool `json:"campaign_layout,omitempty"`
	// CampaignOpacity is how much of the game the campaign box's background
	// covers, in percent (MinCampaignOpacity to 100); the text stays as it is.
	CampaignOpacity int `json:"campaign_opacity,omitempty"`
	// SpeedrunBox shows the campaign's run clock and its splits over the
	// game; it starts off. SpeedrunExpanded lists every act's split, else
	// only the clock and the current act; SpeedrunHotkey switches between
	// the two while the box is on. It shows at SpeedrunCorner, or where the
	// player dragged it (SpeedrunX/Y as with the earnings overlay).
	SpeedrunBox      bool    `json:"speedrun_box,omitempty"`
	SpeedrunExpanded bool    `json:"speedrun_expanded,omitempty"`
	SpeedrunHotkey   string  `json:"speedrun_hotkey"`
	SpeedrunCorner   string  `json:"speedrun_corner,omitempty"`
	SpeedrunX        float64 `json:"speedrun_x,omitempty"`
	SpeedrunY        float64 `json:"speedrun_y,omitempty"`
	// TradeWhispers sets the panel that shows buyers' trade whispers over
	// the game (tradewhisper.go); it starts off.
	TradeWhispers TradeWhisperSettings `json:"trade_whispers"`
	// InfoHotkey reads the item under the cursor and shows each modifier's
	// tier and roll (internal/iteminfo).
	InfoHotkey string `json:"info_hotkey"`
	// SheetHotkey steps through the cheat sheets in SheetIDs over the game
	// (shown one after another, then hidden). SheetScale is their size in
	// percent; they sit at SheetCorner, or where the player dragged them
	// (SheetX/Y as with the earnings overlay).
	SheetHotkey string   `json:"sheet_hotkey"`
	SheetIDs    []string `json:"sheet_ids"`
	SheetScale  int      `json:"sheet_scale,omitempty"`
	SheetCorner string   `json:"sheet_corner,omitempty"`
	SheetX      float64  `json:"sheet_x,omitempty"`
	SheetY      float64  `json:"sheet_y,omitempty"`
}

// The loot box's lines, in the order it shows them: the scan's state, the
// live clock of the map or stay, the inventory (in a map: the read it
// began from), the last map, then the session's figures.
var LootBoxFieldKeys = []string{
	"status", "timer", "inventory", "lastGain", "lastTime",
	"sessionTime", "sessionGain", "sessionNet", "maps", "perMap", "perHour", "perMapHour",
	"avgTime", "mapTime", "restTime", "best",
	"lastExp", "sessionExp", "expPerMap", "expPerHour", "mapsToLevel", "lastGold", "sessionGold", "goldPerMap",
}

// DefaultLootBoxFields are the box's lines until the player picks theirs.
var DefaultLootBoxFields = []string{"status", "inventory", "lastGain", "lastTime", "sessionTime", "perMap"}

// Inventory scan modes: off, or manual: read only when the shortcut is
// pressed. GGG's third-party policy allows one read of the screen per
// manual key press, so there is no mode that reads on its own; the
// automatic modes of earlier versions ("auto", "area") become manual.
const (
	ScanOff    = "off"
	ScanManual = "manual"
)

var InventoryScanModes = []string{ScanOff, ScanManual}

// Where the earnings overlay sits on the game's screen; "custom" is where
// the player dragged it.
var EarningsCorners = []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-right", EarningsCustom}

const EarningsCustom = "custom"

// DefaultEarningsCorner keeps clear of the minimap (top right) and the
// globes and skill bar (bottom).
const DefaultEarningsCorner = "top-center"

// The loot box starts at the top, left of the middle: between the stash
// and the inventory panels and under the earnings overlay.
const (
	defaultLootX = 0.42
	defaultLootY = 0.06
)

// The campaign box starts on the left, clear of the party frames and of the
// minimap and quest list on the right.
const (
	defaultCampaignX = 0.01
	defaultCampaignY = 0.22
)

// The speedrun box starts on the left, under the campaign box.
const (
	defaultSpeedrunX = 0.01
	defaultSpeedrunY = 0.55
)

// The cheat sheet starts on the right, under the minimap.
const (
	defaultSheetX = 0.70
	defaultSheetY = 0.25
)

// MaxSheets caps the sheets the shortcut steps through.
const MaxSheets = 12

// DefaultExpeditionCorner keeps the Expedition box apart from the earnings.
const DefaultExpeditionCorner = "top-left"

// DefaultSettings leaves the overlay off: it registers a global shortcut and
// sends keys to the game, so players opt in from Settings.
func DefaultSettings() Settings {
	s := Settings{
		MainScale:       100,
		CloseMode:       CloseOnClick,
		ObserveListings: true,
		GameEdition:     "auto",
		Enabled:         false,
		Commands:        DefaultChatCommands(),
		AIDelivery:      "clipboard",
		PanelHotkey:     "F9",
		AutoScale:       true,
		UIScale:         100,
		LiveSound:       DefaultLiveSound,
		LiveNotify:      true,
		EarningsCorner:  DefaultEarningsCorner,
		InventoryScan:   ScanOff,
		StashAmount:     999,
		StashCurrency:   "divine",
		SheetIDs:        slices.Clone(DefaultSheetIDs),
		SheetScale:      100,
		CampaignOpacity: DefaultCampaignOpacity,
	}
	for _, h := range hotkeys {
		*h.field(&s) = h.Default
	}
	return s
}

// DefaultSheetIDs are the cheat sheets the sheet shortcut steps through on
// a new install: the app's own, made from its data (see cheatsheet.go).
var DefaultSheetIDs = []string{"builtin:keys", "builtin:rewards", "builtin:waystone"}

// DefaultLiveSound is a short chime distinct from the loot filter's drops.
const DefaultLiveSound = "ShExalted"

// ErrSameHotkey is returned when two of the overlay's shortcuts are the same.
var ErrSameHotkey = errors.New("each overlay shortcut must be different")

// ChatCommand is a shortcut and the chat line it sends. In Text, {last}
// stands for the player who whispered last.
type ChatCommand struct {
	Hotkey string `json:"hotkey"`
	Text   string `json:"text"`
}

// MaxChatCommands caps the list; chat lines are short (MaxChatText).
const (
	MaxChatCommands = 10
	MaxChatText     = 200
	LastWhisperer   = "{last}"
)

// DefaultChatCommands: hideout, do not disturb, invite and a ready reply to
// whoever whispered last.
func DefaultChatCommands() []ChatCommand {
	commands := []ChatCommand{
		{Hotkey: "F5", Text: "/hideout"},
		{Hotkey: "F6", Text: "/dnd"},
		{Hotkey: "F7", Text: "/invite " + LastWhisperer},
		{Hotkey: "F8", Text: "@" + LastWhisperer + " Sold, sorry."},
	}
	if i18n.Current() == i18n.KO {
		commands[3].Text = "@" + LastWhisperer + " 죄송합니다, 이미 판매되었습니다."
		commands = append(commands, ChatCommand{Text: "@" + LastWhisperer + " 잠시만 기다려 주세요."}, ChatCommand{Text: "@" + LastWhisperer + " 감사합니다!"})
	}
	return commands
}

// ChatCommands are the commands ready to bind: a shortcut and a line each.
func (s Settings) ChatCommands() []ChatCommand {
	var out []ChatCommand
	for _, c := range s.Commands {
		if c.Hotkey != "" && c.Text != "" {
			out = append(out, c)
		}
	}
	return out
}

// PriceStarts are the kinds of item a price check tells apart and what each
// can start with, the app's own choice first.
var PriceStarts = map[string][]string{
	"affixed":  {"quick", "quick-broad", "exact", "exact-broad"},
	"base":     {"base", "base-broad", "quick", "quick-broad", "exact", "exact-broad"},
	"unique":   {"exact", "exact-broad"},
	"finished": {"exact", "exact-broad", "quick", "quick-broad"},
	"other":    {"exact", "exact-broad"},
}

func (s *Settings) Normalize() {
	for kind, start := range s.PriceStart {
		if choices := PriceStarts[kind]; !slices.Contains(choices, start) || start == choices[0] {
			delete(s.PriceStart, kind)
		}
	}
	if len(s.PriceStart) == 0 {
		s.PriceStart = nil
	}
	if s.AIDelivery != "claude" && s.AIDelivery != "codex" {
		s.AIDelivery = "clipboard"
	}
	if s.GameEdition != "kakao" && s.GameEdition != "international" {
		s.GameEdition = "auto"
	}
	s.normalizeHotkeys()
	s.LiveSound = strings.TrimSpace(s.LiveSound)
	switch {
	case s.InventoryScan == "auto" || s.InventoryScan == "area":
		s.InventoryScan = ScanManual
	case !slices.Contains(InventoryScanModes, s.InventoryScan):
		s.InventoryScan = ScanOff
	}
	if s.StashAmount <= 0 {
		s.StashAmount = 999
	}
	if s.StashCurrency == "" {
		s.StashCurrency = "divine"
	}
	s.StashAccount = strings.TrimSpace(s.StashAccount)
	s.StashThreshold = max(0, s.StashThreshold)
	if s.Commands == nil {
		s.Commands = DefaultChatCommands()
		if k := strings.TrimSpace(s.HideoutHotkey); k != "" {
			s.Commands[0].Hotkey = k
		}
		if k := strings.TrimSpace(s.DndHotkey); k != "" {
			s.Commands[1].Hotkey = k
		}
	}
	s.HideoutHotkey, s.DndHotkey = "", ""
	s.PanelHotkey = strings.TrimSpace(s.PanelHotkey)
	if s.PanelHotkey == "" {
		s.PanelHotkey = "F9"
	}
	if len(s.Commands) > MaxChatCommands {
		s.Commands = s.Commands[:MaxChatCommands]
	}
	for i := range s.Commands {
		s.Commands[i].Hotkey = strings.TrimSpace(s.Commands[i].Hotkey)
		// One line: a newline in the text would send the rest as a second
		// message.
		text := strings.Join(strings.Fields(s.Commands[i].Text), " ")
		if r := []rune(text); len(r) > MaxChatText {
			text = string(r[:MaxChatText])
		}
		s.Commands[i].Text = text
	}
	if s.LiveSound == "" {
		s.LiveSound = DefaultLiveSound
	}
	if s.CloseMode != CloseOnMovement && s.CloseMode != CloseManually {
		s.CloseMode = CloseOnClick
	}
	if s.MainScale == 0 {
		s.MainScale = 100
	}
	s.MainScale = min(max(s.MainScale, 50), 200)
	if s.UIScale < 50 {
		s.UIScale = 50
	}
	if s.UIScale > 175 {
		s.UIScale = 175
	}
	s.EarningsPosition().normalize(DefaultEarningsCorner, 0, 0)
	// Expedition retains its fractions verbatim and clamps the screen rectangle.
	if !slices.Contains(EarningsCorners, s.ExpeditionCorner) {
		s.ExpeditionCorner = DefaultExpeditionCorner
	}
	s.LootPosition().normalize(EarningsCustom, defaultLootX, defaultLootY)
	s.CampaignPosition().normalize(EarningsCustom, defaultCampaignX, defaultCampaignY)
	s.SpeedrunPosition().normalize(EarningsCustom, defaultSpeedrunX, defaultSpeedrunY)
	s.SheetPosition().normalize(EarningsCustom, defaultSheetX, defaultSheetY)
	s.TradeWhispers.Normalize()
	if s.CampaignOpacity == 0 {
		s.CampaignOpacity = DefaultCampaignOpacity
	}
	s.CampaignOpacity = ClampCampaignOpacity(s.CampaignOpacity)
	if s.SheetScale == 0 {
		s.SheetScale = 100
	}
	s.SheetScale = min(max(s.SheetScale, 50), 200)
	if s.SheetIDs == nil {
		s.SheetIDs = slices.Clone(DefaultSheetIDs)
	}
	var sheets []string
	for _, id := range s.SheetIDs {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(sheets, id) && len(sheets) < MaxSheets {
			sheets = append(sheets, id)
		}
	}
	s.SheetIDs = append([]string{}, sheets...)
	if s.LootBoxFields == nil {
		s.LootBoxFields = slices.Clone(DefaultLootBoxFields)
	} else {
		var fields []string
		for _, k := range LootBoxFieldKeys {
			if slices.Contains(s.LootBoxFields, k) {
				fields = append(fields, k)
			}
		}
		s.LootBoxFields = append([]string{}, fields...)
	}
}

func LoadSettings(path string) Settings {
	s := DefaultSettings()
	raw, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(raw, &s)
		// Older settings take priority over the newly introduced defaults.
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		s.migrateHotkeys(fields)
	}
	s.Normalize()
	return s
}

// HasStartNotice reports whether the settings file at path records the
// start card's state; a file from before the card existed does not.
func HasStartNotice(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil {
		return false
	}
	_, ok := keys["start_notice_hidden"]
	return ok
}

func SaveSettings(path string, s Settings) error {
	s.Normalize()
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return prices.WriteFileAtomic(path, raw)
}

// BoxPosition addresses the existing JSON-backed fields of a draggable Box.
type BoxPosition struct {
	Corner *string
	X, Y   *float64
}

func (s *Settings) EarningsPosition() BoxPosition {
	return BoxPosition{&s.EarningsCorner, &s.EarningsX, &s.EarningsY}
}
func (s *Settings) ExpeditionPosition() BoxPosition {
	return BoxPosition{&s.ExpeditionCorner, &s.ExpeditionX, &s.ExpeditionY}
}
func (s *Settings) LootPosition() BoxPosition { return BoxPosition{&s.LootCorner, &s.LootX, &s.LootY} }
func (s *Settings) CampaignPosition() BoxPosition {
	return BoxPosition{&s.CampaignCorner, &s.CampaignX, &s.CampaignY}
}
func (s *Settings) SpeedrunPosition() BoxPosition {
	return BoxPosition{&s.SpeedrunCorner, &s.SpeedrunX, &s.SpeedrunY}
}
func (s *Settings) SheetPosition() BoxPosition {
	return BoxPosition{&s.SheetCorner, &s.SheetX, &s.SheetY}
}

func (p BoxPosition) normalize(corner string, x, y float64) {
	if !slices.Contains(EarningsCorners, *p.Corner) {
		*p.Corner = corner
		if corner == EarningsCustom {
			*p.X, *p.Y = x, y
		}
	}
	*p.X = min(max(*p.X, 0), 1)
	*p.Y = min(max(*p.Y, 0), 1)
}

// The campaign box's background: DefaultCampaignOpacity is what it has been
// since the box was added; below MinCampaignOpacity only the text is left.
const (
	DefaultCampaignOpacity = 62
	MinCampaignOpacity     = 10
)

// ClampCampaignOpacity keeps a background opacity in its range.
func ClampCampaignOpacity(percent int) int {
	return min(max(percent, MinCampaignOpacity), 100)
}
