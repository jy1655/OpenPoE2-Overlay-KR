// Package atlas holds the endgame maps, by the area ids the game logs for
// them ("MapWaywardIsle"), with their biomes, bosses and the kinds of damage
// those bosses deal. The table (maps.json) is built from PoE2DB by
// build/atlas/build_atlas.py; see NOTICE.
package atlas

import (
	_ "embed"
	"strings"
	"sync"

	"poe2filter/internal/datapack"
)

// The damage types a boss can deal, as maps.json names them.
const (
	Physical  = "physical"
	Fire      = "fire"
	Cold      = "cold"
	Lightning = "lightning"
	Chaos     = "chaos"
)

// Boss is a map's boss: its English name, the Korean client's name, and the
// damage types its skills deal, the hardest-hitting first.
type Boss struct {
	Name   string   `json:"name"`
	KO     string   `json:"ko,omitempty"`
	Damage []string `json:"damage,omitempty"`
}

// Resists are the resistances to bring against the boss: its elemental and
// chaos damage types, in the order of Damage (physical has none).
func (b Boss) Resists() []string {
	var out []string
	for _, d := range b.Damage {
		if d != Physical {
			out = append(out, d)
		}
	}
	return out
}

// Map is one endgame map. ID is what the game logs; Name its English name,
// KO the Korean client's; Biomes in English and BiomesKO in Korean.
type Map struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	KO       string   `json:"ko,omitempty"`
	Biomes   []string `json:"biomes,omitempty"`
	BiomesKO []string `json:"biomesKo,omitempty"`
	Bosses   []Boss   `json:"bosses,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	// Page is the map's PoE2DB page (https://poe2db.tw/<lang>/<Page>).
	Page string `json:"page,omitempty"`
}

// Table is the whole of maps.json.
type Table struct {
	Source  string `json:"source"`
	License string `json:"license"`
	Built   string `json:"built"`
	Maps    []Map  `json:"maps"`
}

//go:embed maps.json
var mapsJSON []byte

var loaded = sync.OnceValues(func() (*Table, map[string]int) {
	t := &Table{}
	if err := datapack.Decode("internal/atlas/maps.json", mapsJSON, t); err != nil {
		panic("atlas: maps.json: " + err.Error())
	}
	byID := make(map[string]int, len(t.Maps))
	for i, m := range t.Maps {
		byID[strings.ToLower(m.ID)] = i
	}
	for old, now := range earlierIDs {
		if i, ok := byID[now]; ok {
			if _, taken := byID[old]; !taken {
				byID[old] = i
			}
		}
	}
	return t, byID
})

// Load returns the table; callers must not change it.
func Load() *Table {
	t, _ := loaded()
	return t
}

// Find returns the map the game logs as id. Ids are matched without regard
// to case, and an id the table lacks is tried again without its last
// "_part" until one matches: the game builds a map under variants of its id
// ("MapCrypt_NoBoss", "MapUberBoss_IronCitadel_Quest", "MapSpring_").
// Hideouts and towns are never maps.
func Find(id string) (Map, bool) {
	t, byID := loaded()
	l := strings.ToLower(strings.TrimSpace(id))
	if !strings.HasPrefix(l, "map") || strings.Contains(l, "hideout") || strings.Contains(l, "town") {
		return Map{}, false
	}
	for l != "" {
		if i, ok := byID[l]; ok {
			return t.Maps[i], true
		}
		cut := strings.LastIndexByte(l, '_')
		if cut < 0 {
			break
		}
		l = l[:cut]
	}
	return Map{}, false
}

// earlierIDs are the ids eight maps had in the table built for 0.5; the 1.0
// table lists the same maps (same names) under other ids. Runs saved before
// keep their map's name.
var earlierIDs = map[string]string{
	"mapbastille": "mapdomicile", "mapbloomingfield": "mapghetto", "mapdecay": "mapplaza", "mapepitaph": "mapseptic",
	"maphiddengrotto": "mapcloister", "mapport": "mapwharf", "mapseepage": "mapcabaret", "mapsteamingsprings": "mapmausoleum",
}
