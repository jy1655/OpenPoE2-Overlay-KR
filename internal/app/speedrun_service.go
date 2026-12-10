package app

import (
	"context"
	"fmt"
	"image"
	"log"
	"slices"
	"strings"
	"time"

	"poe2filter/internal/campaign"
	"poe2filter/internal/overlay"
	"poe2filter/internal/speedrun"
)

// The campaign's speedrun: each character's campaign timed from the game's
// log (internal/speedrun), shown in the tracker and, while it runs, in a
// box over the game with the run's clock and its splits against the best
// run. The log is read only while the box is on or the tracker is open; it
// keeps what it read, so nothing of the log is lost in between.

// The box's window size in window pixels. The window stays this size and
// the box inside it is only as tall as its lines; the rest is see-through
// and lets clicks by.
const (
	speedrunBoxWidth  = 250
	speedrunBoxHeight = 360
)

// speedrunShowsDone is how long the box stays after the run reached the end
// of the campaign.
const speedrunShowsDone = 15 * time.Minute

// SpeedrunActView is one act of a run, with its name. Times are seconds.
type SpeedrunActView struct {
	Act     string  `json:"act"`
	EN      string  `json:"en"`
	TR      string  `json:"tr"`
	KO      string  `json:"ko"`
	World   float64 `json:"world"`
	Town    float64 `json:"town"`
	Trial   float64 `json:"trial"`
	Hideout float64 `json:"hideout"`
	Load    float64 `json:"load"`
	Deaths  int     `json:"deaths"`
	// DeathAreas are where the deaths were, most first.
	DeathAreas []SpeedrunDeathArea `json:"deathAreas"`
	Level      int                 `json:"level"`
	Split      float64             `json:"split"`
	SplitReal  float64             `json:"splitReal"`
}

// SpeedrunDeathArea is an area of an act and how many deaths were there,
// with its name in the Korean client (empty when the guide lacks it).
type SpeedrunDeathArea struct {
	Name   string `json:"name"`
	NameKO string `json:"nameKo"`
	Count  int    `json:"count"`
}

// SpeedrunRunView is a run as the tracker and the box show it. Start, End
// and Last (the character last seen in it) are Unix ms (End 0 while it
// runs); New is a run whose character no line named yet.
type SpeedrunRunView struct {
	ID       string  `json:"id"`
	Char     string  `json:"char"`
	Class    string  `json:"class"`
	Start    int64   `json:"start"`
	End      int64   `json:"end"`
	Last     int64   `json:"last"`
	Done     bool    `json:"done"`
	New      bool    `json:"new"`
	Real     float64 `json:"real"`
	Loadless float64 `json:"loadless"`
	Load     float64 `json:"load"`
	Deaths   int     `json:"deaths"`
	Level    int     `json:"level"`
	Live     bool    `json:"live"`
	Area     string  `json:"area"`
	AreaKO   string  `json:"areaKo"`
	// AreaKind is the kind of the area the character is in (world, town,
	// trial, hideout): a live clock's time goes there.
	AreaKind string            `json:"areaKind"`
	Act      string            `json:"act"`
	Acts     []SpeedrunActView `json:"acts"`
}

// SpeedrunView is the box's state: the run playing now (nil when none)
// with its times as they stood at At (Unix ms; while Current.Live the
// clocks run on from there), and what it is set against.
type SpeedrunView struct {
	On       bool             `json:"on"`
	Placing  bool             `json:"placing"`
	Expanded bool             `json:"expanded"`
	Hotkey   string           `json:"hotkey"`
	Read     bool             `json:"read"`
	At       int64            `json:"at"`
	Current  *SpeedrunRunView `json:"current"`
	Best     speedrun.Best    `json:"best"`
}

func (s *AppService) speedrunBoxOn() bool {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlaySettings.Enabled && s.overlaySettings.SpeedrunBox
}

// speedrunLogPath is the game's log: the one the game showed this time, or
// the one read last.
func (s *AppService) speedrunLogPath() string {
	if path, _ := s.gameLog.Load().(string); path != "" {
		return path
	}
	path := ""
	s.speedrun.With(func(b *speedrun.Book) bool {
		path = b.Pos.Path
		return false
	})
	return path
}

// readSpeedrun reads on what the game's log added; it tells whether
// anything was read.
func (s *AppService) readSpeedrun() bool {
	path := s.speedrunLogPath()
	if path == "" {
		return false
	}
	read, err := s.speedrun.Read(path)
	if err != nil {
		log.Printf("speedrun: read log: %v", err)
	}
	return read
}

// speedrunWanted tells whether the log is to be followed: the box is on or
// the tracker shows.
func (s *AppService) speedrunWanted() bool {
	if s.speedrunBoxOn() {
		return true
	}
	w := s.trackerWindow
	return w != nil && w.IsVisible()
}

// speedrunLoop follows the game's log while it is wanted and tells the box
// and the tracker what changed.
func (s *AppService) speedrunLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	running := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !s.speedrunWanted() {
			continue
		}
		read := s.readSpeedrun()
		_, now := overlay.GameClient()
		if read || now != running {
			running = now
			s.speedrunChanged()
		}
	}
}

// actName is an act's name in English, Turkish and Korean, from the
// campaign guide ("G3" is its "act3", "P1" its "interlude1").
func actName(key string) (en, tr, ko string) {
	id := ""
	if n, ok := strings.CutPrefix(key, "G"); ok {
		id, en = "act"+n, "Act "+n
	} else if n, ok := strings.CutPrefix(key, "P"); ok {
		id, en = "interlude"+n, "Interlude "+n
	}
	tr = en
	for _, a := range campaign.Load().Acts {
		if a.ID == id {
			return a.EN, a.TR, a.KO
		}
	}
	return en, tr, ""
}

// areaName is an area's name in the game, from the campaign guide (its id
// when the guide does not have it), and its Korean name.
func areaName(id string) (name, ko string) {
	if a, _, ok := campaign.Find(id); ok {
		return a.Name, a.KO
	}
	return id, ""
}

func speedrunRunView(r *speedrun.Run, st speedrun.Stats) SpeedrunRunView {
	v := SpeedrunRunView{
		ID: r.ID, Char: r.Char, Class: r.Class, Start: r.Start.UnixMilli(), Last: r.LastAt().UnixMilli(), Done: r.Done(), New: r.Char == "",
		Real: st.Real, Loadless: st.Loadless, Load: st.Load, Deaths: st.Deaths, Level: st.Level,
		Live: st.Live, AreaKind: speedrun.KindOf(st.Area), Act: st.Act, Acts: []SpeedrunActView{},
	}
	v.Area, v.AreaKO = areaName(st.Area)
	if r.Done() {
		v.End = r.End.UnixMilli()
	}
	for _, a := range st.Acts {
		av := SpeedrunActView{
			Act: a.Act, World: a.World, Town: a.Town, Trial: a.Trial, Hideout: a.Hideout, Load: a.Load,
			Deaths: a.Deaths, Level: a.Level, Split: a.Split, SplitReal: a.SplitReal, DeathAreas: []SpeedrunDeathArea{},
		}
		av.EN, av.TR, av.KO = actName(a.Act)
		for id, n := range a.DeathAreas {
			name, ko := areaName(id)
			av.DeathAreas = append(av.DeathAreas, SpeedrunDeathArea{Name: name, NameKO: ko, Count: n})
		}
		slices.SortFunc(av.DeathAreas, func(x, y SpeedrunDeathArea) int {
			if x.Count != y.Count {
				return y.Count - x.Count
			}
			return strings.Compare(x.Name, y.Name)
		})
		v.Acts = append(v.Acts, av)
	}
	return v
}

// speedrunStats are every kept run's times (not live), by id, and which
// runs reached the end.
func speedrunStats(b *speedrun.Book) (map[string]speedrun.Stats, map[string]bool) {
	stats, done := map[string]speedrun.Stats{}, map[string]bool{}
	for _, r := range b.Runs {
		stats[r.ID], done[r.ID] = r.Stats(nil, time.Time{}, false), r.Done()
	}
	return stats, done
}

// GetSpeedrunStatus returns what the speedrun box shows.
func (s *AppService) GetSpeedrunStatus() SpeedrunView {
	st := s.GetOverlaySettings()
	v := SpeedrunView{On: st.Enabled && st.SpeedrunBox, Placing: s.speedrunPlacing.Load(), Expanded: st.SpeedrunExpanded, Hotkey: st.SpeedrunHotkey}
	_, running := overlay.GameClient()
	now := time.Now()
	v.At = now.UnixMilli()
	s.speedrun.With(func(b *speedrun.Book) bool {
		v.Read = b.Pos.Path != ""
		stats, done := speedrunStats(b)
		r, pending := b.Current()
		if r == nil {
			v.Best = speedrun.BestOf(stats, done, "")
			return false
		}
		cur := speedrunRunView(r, r.Stats(pending, now, running && !r.Done()))
		v.Current = &cur
		v.Best = speedrun.BestOf(stats, done, r.ID)
		return false
	})
	return v
}

// GetSpeedrunRuns returns every kept run, the latest first, after reading
// on what the game's log added.
func (s *AppService) GetSpeedrunRuns() []SpeedrunRunView {
	s.readSpeedrun()
	_, running := overlay.GameClient()
	now := time.Now()
	var out []SpeedrunRunView
	s.speedrun.With(func(b *speedrun.Book) bool {
		cur, pending := b.Current()
		for _, r := range b.Runs {
			if r == cur {
				out = append(out, speedrunRunView(r, r.Stats(pending, now, running && !r.Done())))
				continue
			}
			out = append(out, speedrunRunView(r, r.Stats(nil, now, false)))
		}
		return false
	})
	slices.SortFunc(out, func(a, b SpeedrunRunView) int { return int(b.Start - a.Start) })
	if out == nil {
		out = []SpeedrunRunView{}
	}
	return out
}

// GetSpeedrunBest returns what a run is set against: the best of the other
// kept runs (all of them when skip is "").
func (s *AppService) GetSpeedrunBest(skip string) speedrun.Best {
	var best speedrun.Best
	s.speedrun.With(func(b *speedrun.Book) bool {
		stats, done := speedrunStats(b)
		best = speedrun.BestOf(stats, done, skip)
		return false
	})
	return best
}

// DeleteSpeedrun forgets a run; its character starts no new one.
func (s *AppService) DeleteSpeedrun(id string) error {
	found := false
	s.speedrun.With(func(b *speedrun.Book) bool {
		found = b.Delete(id)
		return found
	})
	if !found {
		return fmt.Errorf("speedrun: no run %q", id)
	}
	s.speedrunChanged()
	return nil
}

// SetSpeedrunBox shows or hides the speedrun box over the game.
func (s *AppService) SetSpeedrunBox(on bool) error {
	next := s.GetOverlaySettings()
	next.SpeedrunBox = on
	_, err := s.SaveOverlaySettings(next)
	return err
}

// ToggleSpeedrunExpanded switches the box between the clock alone and every
// act's split.
func (s *AppService) ToggleSpeedrunExpanded() {
	next := s.GetOverlaySettings()
	next.SpeedrunExpanded = !next.SpeedrunExpanded
	if _, err := s.SaveOverlaySettings(next); err != nil {
		log.Printf("speedrun box: %v", err)
	}
}

func (s *AppService) speedrunChanged() {
	if s.app != nil {
		s.app.Event.Emit("speedrun-status", s.GetSpeedrunStatus())
	}
	s.syncSpeedrunBox()
}

// speedrunShowing tells whether a run plays now: one that has not ended,
// or ended a short while ago.
func (s *AppService) speedrunShowing() bool {
	show := false
	s.speedrun.With(func(b *speedrun.Book) bool {
		r, _ := b.Current()
		show = r != nil && (!r.Done() || time.Since(r.End) < speedrunShowsDone)
		return false
	})
	return show
}

// syncSpeedrunBox shows the box over the game while it is the active
// window, the box is on and a run plays, and hides it otherwise.
func (s *AppService) syncSpeedrunBox() {
	defer s.syncGrip("speedrun")
	w := s.speedrunBoxWindow
	if w == nil || s.speedrunPlacing.Load() || s.boxMoving("speedrun") {
		return
	}
	if !s.speedrunBoxOn() || !s.boxesShown.Load() || !s.speedrunShowing() {
		if w.IsVisible() {
			w.Hide()
		}
		return
	}
	client, ok := overlay.GameClient()
	if !ok {
		return
	}
	showOver(w, s.speedrunBoxRect(client))
	giveFocusBack(w)
}

// speedrunBoxRect is the box's place in client for the current settings.
func (s *AppService) speedrunBoxRect(client image.Rectangle) image.Rectangle {
	st := s.GetOverlaySettings()
	dpi := 1.0
	if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
		dpi = float64(screen.ScaleFactor)
	}
	return boxRect(client, st.SpeedrunCorner, st.SpeedrunX, st.SpeedrunY, dpi, speedrunBoxWidth, speedrunBoxHeight)
}

// PlaceSpeedrunBox starts placing the speedrun box over the game.
func (s *AppService) PlaceSpeedrunBox() string {
	w := s.speedrunBoxWindow
	if w == nil {
		return PlaceNoGame
	}
	client, ok := overlay.GameClient()
	if !ok {
		return PlaceNoGame
	}
	s.speedrunPlacing.Store(true)
	w.SetIgnoreMouseEvents(false)
	showOver(w, s.speedrunBoxRect(client))
	s.speedrunChanged()
	return PlaceOK
}

// FinishSpeedrunBoxPlace ends placing; with save, the box keeps the place it
// was dragged to, as a share of the game's client area.
func (s *AppService) FinishSpeedrunBoxPlace(save bool) {
	w := s.speedrunBoxWindow
	if w == nil || !s.speedrunPlacing.Load() {
		return
	}
	if save {
		r, okWin := overlay.WindowRect(uintptr(w.NativeWindow()))
		client, okGame := overlay.GameClient()
		if okWin && okGame && client.Dx() > 0 && client.Dy() > 0 {
			next := s.GetOverlaySettings()
			next.SpeedrunCorner = overlay.EarningsCustom
			next.SpeedrunX = float64(r.Min.X-client.Min.X) / float64(client.Dx())
			next.SpeedrunY = float64(r.Min.Y-client.Min.Y) / float64(client.Dy())
			if _, err := s.SaveOverlaySettings(next); err != nil {
				log.Printf("speedrun box: save place: %v", err)
			}
		}
	}
	w.SetIgnoreMouseEvents(true)
	s.speedrunPlacing.Store(false)
	w.Hide()
	s.speedrunChanged()
}
