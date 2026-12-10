// Package speedrun times each character's campaign from the game's log:
// how long each act took, split into the time in the world, in towns, in
// trials and in the hideout, the loading screens and the deaths, with the
// splits of a speedrun (the run's clock when each new act is first
// entered) to set against the best run.
package speedrun

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The lines of Client.txt read here, as the game writes them:
//
//	2026/11/27 17:11:25 9417359 2caa22f9 [DEBUG Client 5240] Generating level 44 area "G3_town" with seed 1
//	2026/10/16 10:20:29 91681281 4cba6a94 [INFO Client 43956] [LOADING SCREEN] (Jungle Ruins) Duration = 1.99336 seconds
//	2026/06/17 03:13:07 129710187 3ef23347 [INFO Client 20172] : Name (Druid) is now level 10
//	2026/10/03 15:40:17 818208578 3ef23348 [INFO Client 20928] : Name has been slain.
//	2026/09/25 14:31:36 122886656 3ef23348 [INFO Client 7216] : Name has joined the area.
//	2026/06/10 22:24:27 79288328 4f3e4d2a [INFO Client 11892] Async connecting to fra.login.pathofexile2.com:21267
//	2026/09/25 12:23:29 115200109 a1e41579 [INFO Client 12060] Closing game gracefully
//	2026/09/25 12:23:36 ***** LOG FILE OPENING *****
//
// The game connects to the login server when it starts and each time the
// player goes back to the character selection: a character can change only
// there. The log never names the character that plays; a level or a death
// of a name that never joined or left the player's area is the player's
// own (the others in the party do).

var (
	areaRE  = regexp.MustCompile(`\] Generating level (\d+) area "([^"]+)"`)
	loadRE  = regexp.MustCompile(` Client \d+\] \[LOADING SCREEN\] \(.*\) Duration = ([0-9.]+) seconds`)
	levelRE = regexp.MustCompile(`\] : (\S+) \(([^)]+)\) is now level (\d+)\s*$`)
	levelKO = regexp.MustCompile(`\] : (\S+)\(([^)]+)\) 님이 (\d+)레벨이 되었습니다\.\s*$`)
	slainRE = regexp.MustCompile(`\] : (\S+) (?:has been slain|님이 사망했습니다)\.`)
	otherRE = regexp.MustCompile(`\] : (\S+) (?:has (?:joined|left) the area|님이 지역(?:에 들어왔습니다|에서 나갔습니다))\.`)
)

const (
	openMark  = "***** LOG FILE OPENING *****"
	closeMark = "] Closing game graceful"
	loginMark = "] Async connecting to "
)

// lineKind is what a line of the log tells.
type lineKind uint8

const (
	lineNone  lineKind = iota
	lineOpen           // the game started
	lineClose          // the game was closed
	lineLogin          // the character selection (a character may change)
	lineArea           // an area was entered
	lineLoad           // a loading screen ended
	lineLevel          // a name reached a level
	lineSlain          // a name died
	lineOther          // a name joined or left the player's area
)

// line is one line of the log read here.
type line struct {
	kind  lineKind
	at    time.Time
	area  string
	level int
	secs  float64
	name  string
	class string
}

// quick tells the lines that may be read here from the many that are not,
// before any pattern is tried.
func quick(b []byte) bool {
	return bytes.Contains(b, []byte("] : ")) ||
		bytes.Contains(b, []byte("] Generating level ")) ||
		bytes.Contains(b, []byte("[LOADING SCREEN]")) ||
		bytes.Contains(b, []byte(openMark)) ||
		bytes.Contains(b, []byte(closeMark)) ||
		bytes.Contains(b, []byte(loginMark))
}

// parseLine reads a line of the log (without its line end).
func parseLine(s string) (line, bool) {
	at, ok := logTime(s)
	if !ok {
		return line{}, false
	}
	l := line{at: at}
	switch {
	case strings.Contains(s, openMark):
		l.kind = lineOpen
	case strings.Contains(s, closeMark):
		l.kind = lineClose
	case strings.Contains(s, loginMark) && strings.Contains(s, ".login."):
		l.kind = lineLogin
	default:
		if m := areaRE.FindStringSubmatch(s); m != nil {
			l.kind, l.area = lineArea, m[2]
			l.level, _ = strconv.Atoi(m[1])
		} else if m := loadRE.FindStringSubmatch(s); m != nil {
			secs, err := strconv.ParseFloat(m[1], 64)
			if err != nil || secs < 0 {
				return line{}, false
			}
			l.kind, l.secs = lineLoad, secs
		} else if m := levelRE.FindStringSubmatch(s); m != nil {
			l.kind, l.name, l.class = lineLevel, m[1], m[2]
			l.level, _ = strconv.Atoi(m[3])
		} else if m := levelKO.FindStringSubmatch(s); m != nil {
			l.kind, l.name, l.class = lineLevel, m[1], m[2]
			l.level, _ = strconv.Atoi(m[3])
		} else if m := slainRE.FindStringSubmatch(s); m != nil {
			l.kind, l.name = lineSlain, m[1]
		} else if m := otherRE.FindStringSubmatch(s); m != nil {
			l.kind, l.name = lineOther, m[1]
		} else {
			return line{}, false
		}
	}
	return l, true
}

// logTime reads the local time a line of the log starts with.
func logTime(s string) (time.Time, bool) {
	if len(s) < 19 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006/01/02 15:04:05", s[:19], time.Local)
	return t, err == nil
}

// Kinds of area, as the run's times are split.
const (
	KindWorld   = "world"
	KindTown    = "town"
	KindTrial   = "trial"
	KindHideout = "hideout"
)

// StartArea is the campaign's first area: a run begins when a character
// first enters it.
const StartArea = "G1_1"

var actRE = regexp.MustCompile(`^([GP])(\d+)_`)

// ActOf is the act of a campaign area by its id ("G3_town" → "G3", an
// interlude's "P1_2" → "P1"); "" for any other area.
func ActOf(id string) string {
	m := actRE.FindStringSubmatch(id)
	if m == nil {
		return ""
	}
	return m[1] + m[2]
}

// trialChaos is the Trial of Chaos (Act 3); the Trial of the Sekhemas'
// rooms are "Sanctum_…".
const trialChaos = "G3_10"

// KindOf is the kind of area id: hideouts, towns and the ascendancy trials
// by their ids, all else (campaign areas and what opens from them) the
// world.
func KindOf(id string) string {
	l := strings.ToLower(id)
	switch {
	case strings.Contains(l, "hideout"):
		return KindHideout
	case strings.Contains(l, "town"):
		return KindTown
	case strings.HasPrefix(l, "sanctum") || id == trialChaos:
		return KindTrial
	}
	return KindWorld
}

// EndsCampaign tells the areas past the campaign: the first one entered
// ends the run.
func EndsCampaign(id string) bool {
	l := strings.ToLower(id)
	return strings.HasPrefix(l, "map") || strings.HasPrefix(l, "g_endgame")
}
