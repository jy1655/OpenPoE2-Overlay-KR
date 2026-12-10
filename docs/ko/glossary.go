// Package glossary exposes the checked-in Korean trade terminology to the guides.
package glossary

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed glossary.json
var data []byte

type Entry struct {
	KO    string
	Group string
}

var Load = sync.OnceValue(func() struct{ Items, Stats map[string]Entry } {
	var terms struct{ Items, Stats map[string]Entry }
	if err := json.Unmarshal(data, &terms); err != nil {
		panic(err)
	}
	return terms
})
