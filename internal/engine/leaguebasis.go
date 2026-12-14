package engine

import (
	"strings"
	"time"

	"poe2filter/internal/collector"
	"poe2filter/internal/filter"
	"poe2filter/internal/i18n"
)

// A league picked by hand used to stay for good. One picked between seasons
// (Standard, the only market then) so stayed through the next league's
// launch, in the saved profiles too, and every price shown was Standard's: an
// Exalted Orb there is worth a fraction of one in a new league, so a price in
// them read many times too high. Now a hand-picked league remembers the
// current league it was picked under (filter.Config.LeagueSeason) and stays
// only while that is still the current league; otherwise it moves to this
// season's league (resolveLeague).

// leagueListTrust is how old a fetched league list may be and still say
// which league is current, for moving a hand-picked league.
const leagueListTrust = 24 * time.Hour

// leagueSeason splits a league's name into its season and its modes: "HC
// Conquerors of Wraeclast" is the hardcore league of "conquerors of
// wraeclast", "Hardcore" that of "standard". solo marks the modes with no
// trade market of their own to move to (SSF, Ruthless). The mode words are
// the ones collector.MainLeagueCandidate knows, wherever they stand in the
// name ("Foo SSF", a bare "Ruthless").
func leagueSeason(name string) (season string, hardcore, solo bool) {
	low := strings.ToLower(strings.TrimSpace(name))
	if strings.Contains(low, "solo self-found") {
		low, solo = strings.ReplaceAll(low, "solo self-found", " "), true
	}
	var rest []string
	for _, word := range strings.Fields(low) {
		switch word {
		case "hc", "hardcore":
			hardcore = true
		case "ssf", "ruthless":
			solo = true
		default:
			rest = append(rest, word)
		}
	}
	if len(rest) == 0 {
		return "standard", hardcore, solo
	}
	return strings.Join(rest, " "), hardcore, solo
}

// otherSeason reports whether league is another market than the current
// season's: not current itself and not a variant of it (hardcore, SSF).
// Between seasons, when the current league is Standard, nothing counts as
// another season.
func otherSeason(league, current string) bool {
	if strings.TrimSpace(league) == "" || !collector.MainLeagueCandidate(current) {
		return false
	}
	mine, _, _ := leagueSeason(league)
	now, _, _ := leagueSeason(current)
	return mine != now
}

// seasonLeague is where a hand-picked league that is not this season's goes:
// a softcore trade league to Automatic (auto is then true), a hardcore one
// to the season's hardcore league when the list has it. "" means the pick
// stays: an SSF or Ruthless league, or no counterpart on the list.
func seasonLeague(picked, current string, list []string) (league string, auto bool) {
	_, hardcore, solo := leagueSeason(picked)
	switch {
	case solo:
		return "", false
	case !hardcore:
		return current, true
	}
	now, _, _ := leagueSeason(current)
	for _, l := range list {
		if season, hc, alone := leagueSeason(l); hc && !alone && season == now {
			return l, false
		}
	}
	return "", false
}

// confirmedLeague is the current league and the list it came from, ok only
// when a recently fetched list holds it as a seasonal trade league. A list
// never fetched, or kept from long ago because fetching fails, moves nothing.
func (e *Engine) confirmedLeague() (current string, list []string, ok bool) {
	e.leagueMu.Lock()
	defer e.leagueMu.Unlock()
	current, list = e.autoLeague, append([]string(nil), e.leagues...)
	// A softcore trade league by this file's reading of the name too, which
	// knows a mode word wherever it stands ("Foo HC").
	_, hardcore, solo := leagueSeason(current)
	ok = current != "" && !e.leaguesAt.IsZero() && time.Since(e.leaguesAt) < leagueListTrust &&
		containsFold(list, current) && collector.MainLeagueCandidate(current) && !hardcore && !solo
	return current, list, ok
}

// resolveLeague moves a hand-picked league that is not this season's to this
// season's league (seasonLeague). A pick made under a seasonal league stays
// for as long as that league is on the list, whatever is listed first: an
// event league that opens mid-season becomes the current league for
// Automatic (collector.AutoLeague), which is no reason to undo a choice made
// this season. A pick made between seasons, or before the season was
// recorded, stays only while it is the current season's. from is the league
// left, "" when c stays as it is.
func (e *Engine) resolveLeague(c filter.Config) (out filter.Config, from string) {
	if c.LeagueAuto {
		return c, ""
	}
	current, list, ok := e.confirmedLeague()
	if !ok || !otherSeason(c.LeagueName, current) {
		return c, ""
	}
	if under := strings.TrimSpace(c.LeagueSeason); collector.MainLeagueCandidate(under) && containsFold(list, under) {
		return c, ""
	}
	target, auto := seasonLeague(c.LeagueName, current, list)
	if target == "" {
		return c, ""
	}
	from = c.LeagueName
	c.LeagueName, c.LeagueAuto, c.LeagueSeason = target, auto, ""
	if !auto {
		c.LeagueSeason = current
	}
	return c, from
}

// LeagueNote is league when a price from it needs to say so (it is not the
// current league or a variant of it), "" otherwise.
func (e *Engine) LeagueNote(league string) string {
	e.leagueMu.Lock()
	current := e.autoLeague
	e.leagueMu.Unlock()
	if otherSeason(league, current) {
		return strings.TrimSpace(league)
	}
	return ""
}

// PickLeague is the player's choice in a league menu: Automatic, or league
// picked by hand, which stays until its season ends.
func (e *Engine) PickLeague(league string, auto bool) (filter.Config, error) {
	return e.commitConfig(func(c filter.Config) (filter.Config, bool) {
		c.LeagueAuto, c.LeagueSeason = auto, ""
		if !auto {
			c.LeagueName = strings.TrimSpace(league)
			c.LeagueSeason = e.currentAutoLeague()
		}
		return c, true
	})
}

// leagueMove is a hand-picked league moved to this season's, to be announced
// with the run that follows. Listed tells whether the league left is still
// on the trade site's list, so the player can pick it again.
type leagueMove struct {
	From, To string
	Listed   bool
}

// adoptCurrentLeague brings the league in force up to date: a hand-picked
// one left over from before this season moves (resolveLeague), and an
// automatic one takes the current league when an earlier switch could not be
// saved. Nothing is saved when neither applies. It reports whether the
// league changed; an error means the settings could not be saved.
func (e *Engine) adoptCurrentLeague() (bool, error) {
	changed, auto, old := false, false, ""
	saved, err := e.commitConfig(func(c filter.Config) (filter.Config, bool) {
		auto, old = c.LeagueAuto, c.LeagueName
		if auto {
			current := e.currentAutoLeague()
			changed = current != "" && !strings.EqualFold(current, old)
		} else {
			_, from := e.resolveLeague(c)
			changed = from != ""
		}
		return c, changed // the commit itself puts the league in
	})
	if err != nil || !changed {
		return false, err
	}
	if auto {
		e.autoSwitched(old, saved.LeagueName)
	}
	if e.opt.OnConfig != nil {
		e.opt.OnConfig(e.Config())
	}
	return true, nil
}

// autoSwitched notes an automatic league's move for the log and the next
// filter notification.
func (e *Engine) autoSwitched(old, now string) {
	e.leagueMu.Lock()
	e.leagueSwitched = now
	e.leagueMu.Unlock()
	e.logf("%s", i18n.T("log.leagueSwitched", old, now))
}

// leagueMovedBy records that a commit moved a hand-picked league, whoever
// asked for the commit (a run, a profile being switched to, a window saving
// older settings): the saved profiles in the same state move with it and the
// move is announced once, with the filter notification of the run in
// progress, or at once when no run is.
func (e *Engine) leagueMovedBy(from, to string) {
	if err := e.moveProfileLeagues(); err != nil {
		e.logf("[HATA] %v", err)
		e.retrySoon() // the next run tries the profiles again
	}
	_, list, _ := e.confirmedLeague()
	move := &leagueMove{From: from, To: to, Listed: containsFold(list, from)}
	e.logf("%s", i18n.T("log.leagueOff", from, to))
	// Queued and drained under the lock that guards Running: a run that is
	// ending either still takes the move or has already let go of it.
	e.stMu.Lock()
	running := e.st.Running
	if running {
		e.leagueMoves = append(e.leagueMoves, move)
	}
	e.stMu.Unlock()
	if running {
		return
	}
	if e.Config().NotifyEnabled && e.opt.Notify != nil {
		e.opt.Notify(i18n.T("notify.leagueOffTitle", move.To), leagueMoveBody(move))
	}
}

// moveProfileLeagues applies resolveLeague to every saved profile: a profile
// carries its league, and switching to one would otherwise bring an old
// league back for a moment. Every run calls it, so a store that could not be
// written is tried again. The store is written only when it reads as one: a
// file that does not decode is left alone rather than replaced.
func (e *Engine) moveProfileLeagues() error {
	e.profileMu.Lock()
	defer e.profileMu.Unlock()
	st, missing, ok, err := e.readProfileFileErr()
	if !ok {
		if err != nil && !missing {
			return err // the file is there and could not be read now
		}
		return nil
	}
	touched := false
	for i := range st.Profiles {
		if c, from := e.resolveLeague(st.Profiles[i].Config); from != "" {
			st.Profiles[i].Config, touched = c, true
		}
	}
	if !touched {
		return nil
	}
	return e.saveProfiles(st)
}

// takeLeagueMove returns the latest move still to be announced, once, for
// the filter notification to carry; earlier ones stay for the run's end.
func (e *Engine) takeLeagueMove() *leagueMove {
	e.stMu.Lock()
	defer e.stMu.Unlock()
	n := len(e.leagueMoves)
	if n == 0 {
		return nil
	}
	m := e.leagueMoves[n-1]
	e.leagueMoves = e.leagueMoves[:n-1]
	return m
}

// leagueMoveBody is the notification text of a move.
func leagueMoveBody(m *leagueMove) string {
	if m.Listed {
		return i18n.T("notify.leagueOffBody", m.From, m.From)
	}
	return i18n.T("notify.leagueOffGone", m.From)
}
