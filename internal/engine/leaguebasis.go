package engine

import (
	"encoding/json"
	"os"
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

// leagueSeason splits a league's name into its season and its mode markers:
// "HC Conquerors of Wraeclast" is the hardcore league of "conquerors of
// wraeclast", "Hardcore" that of "standard". solo marks the modes with no
// trade market of their own to move to (SSF, Ruthless).
func leagueSeason(name string) (season string, hardcore, solo bool) {
	season = strings.ToLower(strings.TrimSpace(name))
	for again := true; again; {
		again = false
		for _, marker := range []string{"hc ", "hardcore ", "ssf ", "solo self-found ", "ruthless "} {
			if rest, ok := strings.CutPrefix(season, marker); ok {
				season, again = strings.TrimSpace(rest), true
				if marker == "hc " || marker == "hardcore " {
					hardcore = true
				} else {
					solo = true
				}
			}
		}
	}
	if season == "hardcore" {
		season, hardcore = "standard", true
	}
	return season, hardcore, solo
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
	ok = current != "" && !e.leaguesAt.IsZero() && time.Since(e.leaguesAt) < leagueListTrust &&
		containsFold(list, current) && collector.MainLeagueCandidate(current)
	return current, list, ok
}

// resolveLeague moves a hand-picked league that is not this season's and was
// not picked under the current league to this season's league (seasonLeague).
// from is the league left, "" when c stays as it is.
func (e *Engine) resolveLeague(c filter.Config) (out filter.Config, from string) {
	if c.LeagueAuto {
		return c, ""
	}
	current, list, ok := e.confirmedLeague()
	if !ok || !otherSeason(c.LeagueName, current) || strings.EqualFold(strings.TrimSpace(c.LeagueSeason), current) {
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
// picked by hand, which stays until the current league changes.
func (e *Engine) PickLeague(league string, auto bool) (filter.Config, error) {
	return e.commitConfig(func(c filter.Config) filter.Config {
		c.LeagueAuto, c.LeagueSeason = auto, ""
		if !auto {
			c.LeagueName = strings.TrimSpace(league)
			c.LeagueSeason = e.currentAutoLeague()
		}
		return c
	})
}

// leagueMove is a hand-picked league moved to this season's, to be announced
// with the run that follows. Listed tells whether the league left is still
// on the trade site's list, so the player can pick it again.
type leagueMove struct {
	From, To string
	Listed   bool
}

// adoptCurrentLeague moves the league in force when it is a hand-picked one
// left over from before this season (resolveLeague), and the saved profiles
// in the same state: a profile carries its league, and one left behind is
// moved when it is switched to. It reports whether the league changed; an
// error means the settings could not be saved.
func (e *Engine) adoptCurrentLeague() (bool, error) {
	from := ""
	saved, err := e.commitConfig(func(c filter.Config) filter.Config {
		c, from = e.resolveLeague(c)
		return c
	})
	if err != nil || from == "" {
		return false, err
	}
	e.moveProfileLeagues()
	_, list, _ := e.confirmedLeague()
	e.leagueMu.Lock()
	e.leagueMoved = &leagueMove{From: from, To: saved.LeagueName, Listed: containsFold(list, from)}
	e.leagueMu.Unlock()
	e.logf("%s", i18n.T("log.leagueOff", from, saved.LeagueName))
	if e.opt.OnConfig != nil {
		e.opt.OnConfig(saved)
	}
	return true, nil
}

// moveProfileLeagues applies resolveLeague to every saved profile. The store
// is written only when it reads as one: a file that does not decode is left
// alone rather than replaced.
func (e *Engine) moveProfileLeagues() {
	e.profileMu.Lock()
	defer e.profileMu.Unlock()
	var st profileStore
	data, err := os.ReadFile(e.profilesPath())
	if err != nil || json.Unmarshal(data, &st) != nil || st.Version != ProfileShareVersion || len(st.Profiles) == 0 {
		return
	}
	touched := false
	for i := range st.Profiles {
		if c, from := e.resolveLeague(st.Profiles[i].Config); from != "" {
			st.Profiles[i].Config, touched = c, true
		}
	}
	if touched {
		if err := e.saveProfiles(st); err != nil {
			e.logf("[HATA] %v", err)
		}
	}
}

// takeLeagueMove returns the move still to be announced, once.
func (e *Engine) takeLeagueMove() *leagueMove {
	e.leagueMu.Lock()
	defer e.leagueMu.Unlock()
	m := e.leagueMoved
	e.leagueMoved = nil
	return m
}

// leagueMoveBody is the notification text of a move.
func leagueMoveBody(m *leagueMove) string {
	if m.Listed {
		return i18n.T("notify.leagueOffBody", m.From, m.From)
	}
	return i18n.T("notify.leagueOffGone", m.From)
}
