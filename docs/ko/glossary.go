// Package glossary exposes the checked-in Korean trade terminology to the guides.
package glossary

import (
	_ "embed"
	"sync"

	"poe2filter/internal/datapack"
)

//go:embed glossary.json
var data []byte

type Entry struct {
	KO    string
	Group string
	// Kind tells an item's unique name ("unique") from its base type ("base").
	Kind string
	// Category is a base's item kind as the game-language tables name it
	// ("Dagger"), given for a base those tables lack.
	Category string
	// Was are Korean names the trade site gave the item before, which a game
	// client may still show.
	Was []string
}

var Load = sync.OnceValue(func() struct{ Items, Stats, Currency, Filters map[string]Entry } {
	var terms struct{ Items, Stats, Currency, Filters map[string]Entry }
	if err := datapack.Decode("docs/ko/glossary.json", data, &terms); err != nil {
		panic(err)
	}
	return terms
})
