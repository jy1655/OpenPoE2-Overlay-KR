package filter

import (
	"encoding/json"
	"testing"
)

// A config that names no league follows the current one; a league written by
// hand before league_auto existed stays.
func TestLeagueAutoOfAConfigWithoutIt(t *testing.T) {
	for _, c := range []struct {
		json string
		auto bool
	}{
		{`{"language":"en"}`, true},
		{`{"league_name":"Forbidden Rites"}`, true},
		{`{"league_name":"Standard"}`, false},
		{`{"league_name":"Standard","league_auto":true}`, true},
	} {
		cfg := DefaultConfig()
		if err := json.Unmarshal([]byte(c.json), &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.LeagueAuto != c.auto {
			t.Errorf("%s: auto = %v, want %v", c.json, cfg.LeagueAuto, c.auto)
		}
	}
}
