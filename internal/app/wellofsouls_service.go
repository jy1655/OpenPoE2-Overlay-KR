package app

import (
	"errors"
	"log"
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

// wellState holds the modifier tables, loaded at the first read.
type wellState struct {
	once  sync.Once
	table *wellofsouls.Table
	err   error
}

// wellTable loads the craft page's tables from the embedded frontend.
func (s *AppService) wellTable() (*wellofsouls.Table, error) {
	s.well.once.Do(func() {
		if s.frontendFS == nil {
			s.well.err = errors.New("no frontend files")
			return
		}
		for _, dir := range []string{"frontend/dist/craft/data", "craft/data"} {
			if s.well.table, s.well.err = wellofsouls.Load(s.frontendFS, dir); s.well.err == nil {
				return
			}
		}
	})
	return s.well.table, s.well.err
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

// wellView turns the Well of Souls window read off the screen into labels.
func (s *AppService) wellView(panel overlay.WellPanel) ExpeditionView {
	var view ExpeditionView
	switch {
	case panel.Reveal:
		view.Message = "wellReveal"
		return view
	case len(panel.Options) == 0:
		view.Message = "wellEmpty"
		return view
	}
	table, err := s.wellTable()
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
	for i, o := range table.Options(texts, s.recentItemClass()) {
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
