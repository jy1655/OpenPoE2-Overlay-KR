// Package campaign holds the campaign's areas, by the ids the game logs for
// them, with what to watch for in each.
package campaign

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"poe2filter/internal/datapack"
)

// The kinds of note, as the box and the tracker mark them.
const (
	KindMust     = "must"     // a lasting reward or a step not to miss
	KindOptional = "optional" // worth it, but can be skipped
	KindTip      = "tip"      // how to find the way
	KindNext     = "next"     // where to go on
)

// Note is one thing to watch for in an area, in English, Turkish and Korean.
type Note struct {
	Kind string `json:"kind"`
	EN   string `json:"en"`
	TR   string `json:"tr"`
	KO   string `json:"ko,omitempty"`
}

// Area is one campaign area. ID is what the game logs for it, Also the other
// ids the same area can be built under; Name is its name in the game, KO
// the name the Korean client shows on its loading screen.
type Area struct {
	ID    string   `json:"id"`
	Also  []string `json:"also,omitempty"`
	Name  string   `json:"name"`
	KO    string   `json:"ko,omitempty"`
	Notes []Note   `json:"notes"`
}

// Act is an act or interlude, its areas in the order they are played.
type Act struct {
	ID    string `json:"id"`
	EN    string `json:"en"`
	TR    string `json:"tr"`
	KO    string `json:"ko,omitempty"`
	Areas []Area `json:"areas"`
}

// Guide is the whole campaign. Credit is the notice of the notes' source.
// Built is when the guide was written; a downloaded guide is used only when
// it is newer than the one built into the app.
type Guide struct {
	Built  time.Time `json:"built"`
	Acts   []Act     `json:"acts"`
	Credit string    `json:"credit"`
}

//go:embed guide.json
var guideJSON []byte

//go:embed LICENSE.path-of-levelling-2
var credit string

// embedded is the guide built into the app; a signed data pack's guide
// stands in for it when it reads.
var embedded = sync.OnceValue(func() *Guide {
	if packed := datapack.Bytes("internal/campaign/guide.json", nil); packed != nil {
		if g, err := Parse(packed); err == nil {
			return g
		}
	}
	g, err := Parse(guideJSON)
	if err != nil {
		panic("campaign: guide.json: " + err.Error())
	}
	return g
})

// downloaded is a newer guide from a game-data pack, or nil.
var downloaded atomic.Pointer[Guide]

// Parse reads a guide file and checks it can drive the box and the tracker.
func Parse(raw []byte) (*Guide, error) {
	g := &Guide{}
	if err := json.Unmarshal(raw, g); err != nil {
		return nil, err
	}
	if len(g.Acts) == 0 {
		return nil, errors.New("no acts")
	}
	for _, act := range g.Acts {
		if act.ID == "" || len(act.Areas) == 0 {
			return nil, fmt.Errorf("act %q has no areas", act.ID)
		}
		for _, a := range act.Areas {
			if a.ID == "" || a.Name == "" {
				return nil, fmt.Errorf("act %s: an area without id or name", act.ID)
			}
		}
	}
	g.Credit = credit
	return g, nil
}

// Load returns the guide in use; callers must not change it.
func Load() *Guide {
	if g := downloaded.Load(); g != nil {
		return g
	}
	return embedded()
}

// EmbeddedBuilt is when the guide built into the app was written.
func EmbeddedBuilt() time.Time { return embedded().Built }

// Use puts a downloaded guide in place of the built-in one; nil goes back
// to the built-in guide.
func Use(g *Guide) { downloaded.Store(g) }

// Find returns the area the game logs as id, with its act.
func Find(id string) (Area, Act, bool) {
	for _, act := range Load().Acts {
		for _, a := range act.Areas {
			if a.ID == id {
				return a, act, true
			}
			for _, other := range a.Also {
				if other == id {
					return a, act, true
				}
			}
		}
	}
	return Area{}, Act{}, false
}
