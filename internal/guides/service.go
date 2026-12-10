package guides

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"poe2filter/internal/overlay"
)

// Service is the API of the Patch notes and Build guide tabs. Its methods
// are exposed to the frontend through generated bindings.
type Service struct {
	fetch *Fetcher

	gemsOnce sync.Once
	gems     *GemMatcher
}

// NewService keeps its cache under dataDir/guides.
func NewService(dataDir string) *Service {
	return &Service{fetch: NewFetcher(filepath.Join(dataDir, "guides"))}
}

func (s *Service) matcher() *GemMatcher {
	s.gemsOnce.Do(func() {
		english, support := overlay.LocaleByLang("ko").GemEnglishNames()
		s.gems = NewGemMatcher(english, support)
	})
	return s.gems
}

// PatchNoteIndex returns the patch-note versions, newest first. The sites
// are asked at most every few hours unless force.
func (s *Service) PatchNoteIndex(ctx context.Context, force bool) PatchIndex {
	return s.fetch.Index(ctx, force)
}

// PatchNote returns a release's notes in "ko" or "en", tagged for the
// filters and with the gems each line names.
func (s *Service) PatchNote(ctx context.Context, key, lang string, force bool) (*PatchDoc, error) {
	idx := s.fetch.Index(ctx, false)
	for _, e := range idx.Entries {
		if e.Key != key {
			continue
		}
		src := e.KO
		if lang == "en" {
			src = e.EN
		}
		if src == nil {
			return nil, errors.New("no " + lang + " copy of " + key)
		}
		doc, err := s.fetch.Doc(ctx, *src, force)
		if err != nil {
			return nil, err
		}
		lines := Annotate(doc.Lines, s.matcher())
		if lines == nil {
			lines = []PatchLine{}
		}
		return &PatchDoc{Key: key, Lang: lang, Title: src.Title, URL: src.URL, FetchedAt: doc.FetchedAt, Lines: lines}, nil
	}
	return nil, errors.New("unknown patch note: " + key)
}

// BuildView is a loaded build with each variant's shop search strings.
type BuildView struct {
	Build *Build        `json:"build"`
	Shop  []VariantShop `json:"shop"` // per variant, same order
}

// VariantShop are a variant's search strings for the Korean and the
// international client.
type VariantShop struct {
	KO ShopRegex `json:"ko"`
	EN ShopRegex `json:"en"`
}

type koNamer struct{ loc *overlay.Locale }

func (n koNamer) Gem(english string) string {
	if local := n.loc.GemDisplayName(english); local != english {
		return local
	}
	return ""
}

func (n koNamer) Item(english string) string {
	if local := n.loc.ItemDisplayName(english); local != english {
		return local
	}
	return ""
}

// LoadBuild reads a PoB export code, a pobb.in or poe.ninja link, or the
// path of a saved build XML.
func (s *Service) LoadBuild(ctx context.Context, input string) (*BuildView, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	data, err := s.fetch.LoadBuildXML(ctx, input)
	if err != nil {
		return nil, err
	}
	var names Namer
	if loc := overlay.LocaleByLang("ko"); loc != nil {
		names = koNamer{loc}
	}
	b, err := ParseBuild(data, names)
	if err != nil {
		return nil, err
	}
	view := &BuildView{Build: b}
	for _, v := range b.Variants {
		view.Shop = append(view.Shop, VariantShop{
			KO: BuildShopRegex(v.Items, true, ShopRegexLimit),
			EN: BuildShopRegex(v.Items, false, ShopRegexLimit),
		})
	}
	return view, nil
}

// SuggestVariant returns the index of the variant meant for a character
// level, or -1.
func (s *Service) SuggestVariant(variants []Variant, level int) int {
	return MatchVariant(variants, level)
}

// linkHosts are the sites the tabs link to.
var linkHosts = map[string]bool{
	"pathofexile2.com": true, "poe2.kakaogames.com": true, "www.pathofexile.com": true,
	"poe.kakaogames.com": true, "poe2db.tw": true, "pobb.in": true, "poe.ninja": true,
}

// LinkAllowed tells whether OpenLink opens an address: https on one of the
// patch-note, database or build-sharing sites.
func LinkAllowed(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && linkHosts[strings.ToLower(u.Host)]
}

// OpenLink opens a patch note's thread or a gem's database page in the
// browser.
func (s *Service) OpenLink(raw string) error {
	if !LinkAllowed(raw) {
		return errors.New("link not allowed")
	}
	app := application.Get()
	if app == nil {
		return errors.New("no application")
	}
	return app.Browser.OpenURL(raw)
}
