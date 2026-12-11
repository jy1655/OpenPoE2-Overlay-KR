package overlay

// Add an overlay hotkey with one table row pointing at its Settings field,
// one action registration in app, and its locale strings. Rows retain Windows registration order.

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// HotkeySpec also supplies the public metadata used by the settings UI.
type HotkeySpec struct {
	ID           string `json:"id"`
	JSONKey      string `json:"jsonKey"`
	Default      string `json:"default"`
	AddedIn      bool   `json:"-"` // Try the default when upgrading a file missing this key.
	Group        string `json:"group"`
	LabelKey     string `json:"labelKey"`
	HintKey      string `json:"hintKey"`
	displayOrder int    // Position on the settings screen.
	field        func(*Settings) *string
}

func (h HotkeySpec) Binding(s *Settings) string { return *h.field(s) }

func HotkeyTable() []HotkeySpec { return slices.Clone(hotkeys) }

// HotkeySettingsRows returns an independent copy in screen order.
func HotkeySettingsRows() []HotkeySpec {
	rows := HotkeyTable()
	slices.SortFunc(rows, func(a, b HotkeySpec) int { return cmp.Compare(a.displayOrder, b.displayOrder) })
	return rows
}

var hotkeys = []HotkeySpec{
	{"check", "hotkey", "Alt+E", false, "priceCheck", "hk.check", "hk.checkHint", 1, func(s *Settings) *string { return &s.Hotkey }},
	{"market", "market_hotkey", "Alt+M", false, "priceCheck", "hk.market", "hk.marketHint", 6, func(s *Settings) *string { return &s.MarketHotkey }},
	{"craft", "craft_hotkey", "Alt+F", false, "craft", "hk.craftKey", "hk.craftKeyHint", 10, func(s *Settings) *string { return &s.CraftHotkey }},
	{"guide", "guide_hotkey", "Alt+G", true, "campaign", "hk.guide", "hk.guideHint", 16, func(s *Settings) *string { return &s.GuideHotkey }},
	{"seller", "seller_hotkey", "Ctrl+End", true, "priceCheck", "hk.seller", "hk.sellerHint", 2, func(s *Settings) *string { return &s.SellerHotkey }},
	{"db", "db_hotkey", "Alt+D", true, "priceCheck", "links.dbAction", "links.dbHint", 4, func(s *Settings) *string { return &s.DBHotkey }},
	{"links", "links_hotkey", "Alt+L", true, "priceCheck", "links.title", "links.menuHint", 5, func(s *Settings) *string { return &s.LinksHotkey }},
	{"quick_filter", "quick_filter_hotkey", "Alt+Shift+H", true, "priceCheck", "quick.title", "quick.hotkey", 7, func(s *Settings) *string { return &s.QuickFilterHotkey }},
	{"hide", "hide_hotkey", "Alt+H", false, "priceCheck", "hk.hide", "hk.hideHint", 8, func(s *Settings) *string { return &s.HideHotkey }},
	{"info", "info_hotkey", "Alt+W", true, "priceCheck", "ii.key", "ii.keyHint", 9, func(s *Settings) *string { return &s.InfoHotkey }},
	{"sheet", "sheet_hotkey", "Alt+C", true, "campaign", "sheet.key", "sheet.keyHint", 18, func(s *Settings) *string { return &s.SheetHotkey }},
	{"ai", "ai_hotkey", "Alt+V", true, "priceCheck", "ai.ask", "ai.hint", 3, func(s *Settings) *string { return &s.AIHotkey }},
	{"expedition", "expedition_hotkey", "Alt+Q", false, "expedition", "hk.read", "hk.readHint", 11, func(s *Settings) *string { return &s.ExpeditionHotkey }},
	{"tracker", "tracker_hotkey", "Alt+K", false, "tracker", "hk.trackerKey", "tracker.hotkeyHint", 15, func(s *Settings) *string { return &s.TrackerHotkey }},
	{"expedition_undo", "expedition_undo_hotkey", "Alt+Shift+Q", false, "expedition", "hk.undo", "expedition.undoHotkeyHint", 12, func(s *Settings) *string { return &s.ExpeditionUndoHotkey }},
	{"expedition_reset", "expedition_reset_hotkey", "", false, "expedition", "hk.reset", "expedition.resetHotkeyHint", 13, func(s *Settings) *string { return &s.ExpeditionResetHotkey }},
	{"stash", "stash_hotkey", "Alt+T", true, "stash", "stash.title", "stash.hint", 19, func(s *Settings) *string { return &s.StashHotkey }},
	{"ritual", "ritual_hotkey", "Alt+R", true, "expedition", "ritual.hotkey", "ritual.hotkeyHint", 14, func(s *Settings) *string { return &s.RitualHotkey }},
	{"speedrun", "speedrun_hotkey", "Alt+Shift+T", false, "campaign", "hk.speedrunKey", "speedrun.hotkeyHint", 17, func(s *Settings) *string { return &s.SpeedrunHotkey }},
	{"inventory_scan", "inventory_scan_hotkey", "Alt+I", false, "inventory", "invscan.hotkey", "invscan.hotkeyHint", 20, func(s *Settings) *string { return &s.InventoryScanHotkey }},
	{"screenshot", "screenshot_hotkey", "Alt+F11", true, "feedback", "fb.shotKey", "fb.shotKeyHint", 21, func(s *Settings) *string { return &s.ScreenshotHotkey }},
}

func specByID(id string) HotkeySpec {
	for _, h := range hotkeys {
		if h.ID == id {
			return h
		}
	}
	panic("unknown overlay hotkey: " + id)
}

// visitKeys shares the table walk with validation. Old normalization rules
// checked only the original bindings plus particular predecessors.
func (s *Settings) visitKeys(include func(string) bool, visit func(string), legacy bool) {
	for _, h := range hotkeys {
		if include == nil || include(h.ID) {
			visit(h.Binding(s))
		}
	}
	visit(s.PanelHotkey)
	if legacy {
		visit(s.HideoutHotkey)
	}
	for _, c := range s.Commands {
		visit(c.Hotkey)
	}
}

func (s *Settings) uses(key string, extra ...string) bool {
	used := false
	s.visitKeys(func(id string) bool {
		switch id {
		case "check", "market", "craft", "hide":
			return true
		}
		return slices.Contains(extra, id)
	}, func(k string) {
		if strings.EqualFold(strings.TrimSpace(k), key) {
			used = true
		}
	}, true)
	return used
}

func (s Settings) DistinctHotkeys() error {
	seen := map[string]bool{}
	var err error
	s.visitKeys(nil, func(k string) {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" {
			return
		}
		if seen[k] {
			err = ErrSameHotkey
		}
		seen[k] = true
	}, false)
	return err
}

func (s *Settings) normalizeHotkeys() {
	for _, h := range hotkeys {
		// These three settings historically preserve whitespace on save.
		switch h.ID {
		case "quick_filter", "db", "links":
			continue
		}
		key := h.field(s)
		*key = strings.TrimSpace(*key)
	}
	for _, id := range []string{"check", "market", "craft", "hide"} {
		h := specByID(id)
		if key := h.field(s); *key == "" && (id != "hide" || !s.uses(h.Default)) {
			*key = h.Default
		}
	}
	clearClash := func(id, key string, extra ...string) {
		field := specByID(id).field(s)
		if strings.EqualFold(*field, key) && s.uses(key, extra...) {
			*field = ""
		}
	}
	clearClash("expedition", specByID("expedition").Default)
	clearClash("tracker", specByID("tracker").Default, "expedition")
	clearClash("expedition_undo", specByID("expedition_undo").Default)
	clearClash("inventory_scan", specByID("inventory_scan").Default, "expedition", "tracker", "expedition_undo", "expedition_reset")
	clearClash("speedrun", "Alt+T", "expedition", "tracker", "expedition_undo", "expedition_reset", "inventory_scan")
}

func (s *Settings) migrateHotkeys(fields map[string]json.RawMessage) {
	for _, h := range hotkeys {
		if h.AddedIn && h.ID != "stash" && fields[h.JSONKey] == nil {
			*h.field(s) = ""
		}
	}
	tryDefault := func(h HotkeySpec) {
		field := h.field(s)
		*field = h.Default
		if s.DistinctHotkeys() != nil {
			*field = ""
		}
	}
	// AI was assigned before restoring the old speedrun default and before
	// Normalize converted legacy chat commands. Keep those precedence rules.
	ai := specByID("ai")
	if fields[ai.JSONKey] == nil {
		tryDefault(ai)
	}
	stash := specByID("stash")
	if fields != nil && fields[stash.JSONKey] == nil {
		speedrun := specByID("speedrun")
		if fields[speedrun.JSONKey] == nil {
			*speedrun.field(s) = "Alt+T"
		}
		s.Normalize()
		if s.DistinctHotkeys() != nil {
			*stash.field(s) = ""
		}
	}
	s.Normalize()
	for _, h := range hotkeys {
		if h.AddedIn && h.ID != "ai" && h.ID != "stash" && fields[h.JSONKey] == nil {
			tryDefault(h)
		}
	}
}
