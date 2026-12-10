package campaign

import (
	_ "embed"
	"net/url"
	"sync"

	"poe2filter/internal/datapack"
)

// The campaign areas' layout pictures and where to read more about an
// area. The pictures (frontend/public/layouts/<AreaID>/<path>.jpg) are the
// zone layouts of the act-decoder in Lailloken's Exile-UI (MIT); the
// manifest, layouts.json, says which area has which and links each area to
// its PoE2DB and poe2wiki pages. Both are built by
// build/layouts/build_layouts.py; see NOTICE.

// Layout is what the campaign box can show of an area's layout.
type Layout struct {
	// Pictures are the area's pictures in the order of their clue paths.
	Pictures []Picture `json:"pictures,omitempty"`
	// Legend is the address of the pictures' legend ("" when none).
	Legend string `json:"legend,omitempty"`
	// Page is the area's page on PoE2DB in Korean, Wiki on poe2wiki; ""
	// when not known.
	Page string `json:"page,omitempty"`
	Wiki string `json:"wiki,omitempty"`
}

// Picture is one layout picture. Path is its branch of clues: "2" is what
// the minimap shows at the entrance in the second case, "2_1" how the area
// lies (or the next clue) after it, "x" any case.
type Picture struct {
	Path string `json:"path"`
	URL  string `json:"url"`
}

type layoutEntry struct {
	Pictures []string `json:"pictures"`
	PoE2DB   string   `json:"poe2db"`
	Wiki     string   `json:"wiki"`
}

// LayoutManifest is the whole of layouts.json.
type LayoutManifest struct {
	Source  string                 `json:"source"`
	License string                 `json:"license"`
	Commit  string                 `json:"commit"`
	Built   string                 `json:"built"`
	MaxSide int                    `json:"maxSide"`
	Legend  string                 `json:"legend"`
	Areas   map[string]layoutEntry `json:"areas"`
}

//go:embed layouts.json
var layoutsJSON []byte

// Layouts returns the manifest; callers must not change it.
var Layouts = sync.OnceValue(func() *LayoutManifest {
	m := &LayoutManifest{}
	if err := datapack.Decode("internal/campaign/layouts.json", layoutsJSON, m); err != nil {
		panic("campaign: layouts.json: " + err.Error())
	}
	return m
})

// PicturesBase is where the frontend serves the pictures from.
const PicturesBase = "/layouts/"

// PictureURL is the address of picture path of area id.
func PictureURL(id, path string) string {
	return PicturesBase + url.PathEscape(id) + "/" + url.PathEscape(path) + ".jpg"
}

// LayoutOf returns what is known of the layout of the campaign area id
// (as the guide names it: Area.ID).
func LayoutOf(id string) (Layout, bool) {
	m := Layouts()
	e, ok := m.Areas[id]
	if !ok {
		return Layout{}, false
	}
	var l Layout
	for _, p := range e.Pictures {
		l.Pictures = append(l.Pictures, Picture{Path: p, URL: PictureURL(id, p)})
	}
	if len(e.Pictures) > 0 && m.Legend != "" {
		l.Legend = PicturesBase + m.Legend
	}
	if e.PoE2DB != "" {
		l.Page = PoE2DBURL(e.PoE2DB)
	}
	if e.Wiki != "" {
		l.Wiki = WikiURL(e.Wiki)
	}
	return l, true
}

// WikiURL is the poe2wiki page named page ("Area:G1~2").
func WikiURL(page string) string {
	return "https://www.poe2wiki.net/wiki/" + url.PathEscape(page)
}

// PoE2DBURL is the Korean PoE2DB page named page ("Clearfell").
func PoE2DBURL(page string) string {
	return "https://poe2db.tw/kr/" + url.PathEscape(page)
}
