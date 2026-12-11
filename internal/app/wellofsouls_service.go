package app

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/overlay"
	"poe2filter/internal/wellofsouls"
)

// copiedItemFor is how long the last copied item is taken to be the one in
// the Well of Souls.
const copiedItemFor = 30 * time.Minute

// copiedItem is the class of the item the player copied last (Alt+E, Alt+H
// or Alt+F).
type copiedItem struct {
	mu    sync.Mutex
	class string
	at    time.Time
}

func (s *AppService) rememberItem(item *overlay.Item) {
	if item == nil || item.Class == "" {
		return
	}
	s.lastItem.mu.Lock()
	s.lastItem.class, s.lastItem.at = item.Class, time.Now()
	s.lastItem.mu.Unlock()
}

func (s *AppService) recentItemClass() string {
	s.lastItem.mu.Lock()
	defer s.lastItem.mu.Unlock()
	if time.Since(s.lastItem.at) > copiedItemFor {
		return ""
	}
	return s.lastItem.class
}

// wellState holds the modifier tables, loaded at the first read and again
// when the game data in use changes, and the table of the game's language
// made from them.
type wellState struct {
	loadMu sync.Mutex
	loaded bool
	gen    int // the game-data generation the table was made from
	table  *wellofsouls.Table
	err    error

	mu     sync.Mutex
	lang   string
	langAt int64
	from   *wellofsouls.Table // the table inLang was made from
	inLang *wellofsouls.Table
}

// wellTable loads the craft page's tables: a game-data pack's when one is in
// use, otherwise the embedded frontend's.
func (s *AppService) wellTable() (*wellofsouls.Table, error) {
	s.well.loadMu.Lock()
	defer s.well.loadMu.Unlock()
	gen := 0
	if s.gamedata != nil {
		gen = s.gamedata.Generation()
	}
	if s.well.loaded && s.well.gen == gen {
		return s.well.table, s.well.err
	}
	s.well.loaded, s.well.gen = true, gen
	if s.frontendFS == nil {
		s.well.table, s.well.err = nil, errors.New("no frontend files")
		return nil, s.well.err
	}
	for _, dir := range []string{"frontend/dist/craft/data", "craft/data"} {
		fsys := s.frontendFS
		if s.gamedata != nil {
			fsys = s.gamedata.CraftFS(fsys, dir)
		}
		if s.well.table, s.well.err = wellofsouls.Load(fsys, dir); s.well.err == nil {
			break
		}
	}
	return s.well.table, s.well.err
}

// wellTableIn is the tables reading the game's language: the trade site's
// catalog in that language gives each modifier's wording there. It is made
// again when the catalog was fetched anew.
func (s *AppService) wellTableIn(loc *overlay.Locale) (*wellofsouls.Table, error) {
	table, err := s.wellTable()
	if err != nil || loc == nil {
		return table, err
	}
	if overlay.LocaleCatalog == nil {
		return nil, errors.New("no catalog for the game's language")
	}
	local, err := overlay.LocaleCatalog(loc.Lang)
	if err != nil {
		return nil, err
	}
	s.well.mu.Lock()
	defer s.well.mu.Unlock()
	if s.well.inLang != nil && s.well.lang == loc.Lang && s.well.langAt == local.UpdatedAtMs && s.well.from == table {
		return s.well.inLang, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	english, err := s.overlayCatalog.Load(ctx)
	if err != nil {
		return nil, err
	}
	s.well.inLang = table.InLanguage(wellWordings(local, english))
	s.well.lang, s.well.langAt, s.well.from = loc.Lang, local.UpdatedAtMs, table
	return s.well.inLang, nil
}

// wellWordings pairs every stat's wording in a game language with its
// English one (the site's language editions share the stat ids).
func wellWordings(local, english overlay.Catalog) []wellofsouls.Wording {
	byID := map[string]string{}
	for _, g := range local.Stats {
		for _, e := range g.Entries {
			if _, ok := byID[e.ID]; !ok {
				byID[e.ID] = e.Text
			}
		}
	}
	var words []wellofsouls.Wording
	for _, g := range english.Stats {
		for _, e := range g.Entries {
			if l, ok := byID[e.ID]; ok && !strings.HasPrefix(e.ID, "pseudo.") {
				words = append(words, wellofsouls.Wording{Local: l, English: e.Text})
			}
		}
	}
	return words
}

// WellLabel is the label of one modifier the Well of Souls offers (see
// wellofsouls.Option), with the modifier's box on the screen and the height
// of one of its lines: physical pixels of the game's client area.
type WellLabel struct {
	Text   string  `json:"text"`
	Found  bool    `json:"found"`
	Lord   string  `json:"lord"`
	TierLo int     `json:"tierLo"`
	TierHi int     `json:"tierHi"`
	OfLo   int     `json:"ofLo"`
	OfHi   int     `json:"ofHi"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	LineH  float64 `json:"lineH"`
}

// wellView turns the Well of Souls window read off the screen into labels;
// loc is the game's language (nil for English).
func (s *AppService) wellView(panel overlay.WellPanel, loc *overlay.Locale) ExpeditionView {
	var view ExpeditionView
	switch {
	case panel.Reveal:
		view.Message = "wellReveal"
		return view
	case len(panel.Options) == 0:
		view.Message = "wellEmpty"
		return view
	}
	table, err := s.wellTableIn(loc)
	if err != nil {
		log.Printf("well of souls: tables: %v", err)
		view.Message = "error"
		return view
	}
	view.PanelRight = panel.Right
	texts := make([]string, len(panel.Options))
	for i, o := range panel.Options {
		texts[i] = o.Text
	}
	// A modifier read more than once: the read the tables make most of.
	for i, o := range panel.Options {
		if len(o.Reads) > 1 {
			texts[i] = table.Pick(o.Reads)
		}
	}
	options := table.Options(texts, s.recentItemClass())
	// Nothing offered is a modifier: not the options (the window before
	// Reveal, read without its button).
	if !slices.ContainsFunc(options, func(o wellofsouls.Option) bool { return o.Found }) {
		view.Message = "wellEmpty"
		return view
	}
	for i, o := range options {
		box := panel.Options[i]
		view.Well = append(view.Well, WellLabel{Text: o.Text, Found: o.Found, Lord: o.Lord,
			TierLo: o.TierLo, TierHi: o.TierHi, OfLo: o.OfLo, OfHi: o.OfHi, Min: o.Min, Max: o.Max,
			X: box.X, Y: box.Y, W: box.W, H: box.H, LineH: box.LineH})
		if o.TierLo != o.TierHi {
			view.WellSpan = true
		}
	}
	return view
}
