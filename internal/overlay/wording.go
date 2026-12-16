package overlay

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// wording.json lists stats the game words differently by value, from its stat
// description files: a Ritual Dagger's implicit reads "Ambushing Hits with this
// Weapon inflict Corrupted Blood on Hit equal to 33% of Damage dealt", while
// the trade site names the same stat after its other wording, "Ambushing Hits
// with this Weapon are Corrupting" (the game's text for a value of 100). A
// stat's negative side ("reduced", "slower") is left out; the matcher turns
// those itself.
//
//go:embed data/wording.json
var wordingJSON []byte

var wordingIndex = sync.OnceValue(func() map[string][]string {
	var doc struct {
		Groups [][]string `json:"groups"`
	}
	index := map[string][]string{}
	if json.Unmarshal(wordingJSON, &doc) != nil {
		return index
	}
	for _, group := range doc.Groups {
		norm := make([]string, len(group))
		for i, text := range group {
			norm[i] = normalizeStat(text)
		}
		for i, key := range norm {
			for j, other := range norm {
				if i != j && other != key {
					index[key] = append(index[key], other)
				}
			}
		}
	}
	return index
})

// otherWordings are the stat's other wordings for a normalized line.
func otherWordings(normalized string) []string {
	return wordingIndex()[normalized]
}
