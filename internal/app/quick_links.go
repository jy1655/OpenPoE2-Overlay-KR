package app

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"poe2filter/internal/edition"
	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
)

type QuickLinkService struct {
	settings     settingsAccess
	edition      func() edition.Edition
	showSettings func(string)
	openPage     func(string) error
	refresh      func()
}

var standardLinks = []struct{ id, url string }{
	{"trade", ""},
	{"official", "https://poe2.kakaogames.com"},
	{"patch", ""},
	{"db", "https://poe2db.tw/kr/"},
	{"ninja", "https://poe.ninja/poe2/builds"},
	{"pobb", "https://pobb.in"},
	{"craft", "https://www.craftofexile.com/?game=poe2"},
	{"scout", "https://poe2scout.com"},
	{"inven", "https://www.inven.co.kr/board/poe/6317"},
	{"dc", "https://gall.dcinside.com/mgallery/board/lists/?id=poe2"},
	{"pob", "https://github.com/PathOfBuildingCommunity/PathOfBuilding-PoE2/releases"},
}

func (s *QuickLinkService) QuickLinks() []overlay.QuickLink {
	cfg := s.settings.Get()
	ed := s.edition()
	links := make([]overlay.QuickLink, 0, len(standardLinks)+len(cfg.CustomLinks))
	for _, def := range standardLinks {
		address, key := def.url, def.id
		if def.id == "trade" {
			address, key = ed.QuickLink()
		}
		links = append(links, overlay.QuickLink{ID: def.id, Label: i18n.T("links." + key), URL: address})
	}
	for _, link := range cfg.CustomLinks {
		if overlay.ValidCustomLinks([]overlay.QuickLink{link}) {
			links = append(links, link)
		}
	}
	return links
}

func (s *QuickLinkService) OpenQuickLink(id string) error {
	for _, link := range s.QuickLinks() {
		if link.ID != id {
			continue
		}
		if id == "patch" {
			s.showSettings("patchNotes")
			return nil
		}
		if overlay.ValidLinkURL(link.URL) {
			return s.openPage(link.URL)
		}
	}
	return errors.New(i18n.T("links.failed"))
}

func (s *QuickLinkService) SaveCustomLinks(links []overlay.QuickLink) error {
	if !overlay.ValidCustomLinks(links) {
		return errors.New(i18n.T("links.invalid"))
	}
	_, err := s.settings.Update(func(next *overlay.Settings) { next.CustomLinks = slices.Clone(links) })
	return err
}

func (s *AppService) refreshQuickLinks() {
	if s.relabel != nil {
		s.relabel()
	}
	if s.app != nil {
		s.app.Event.Emit("quick-links-changed")
	}
}

func itemDBURL(item overlay.Item) string {
	name := item.BaseType
	if (item.Rarity == "unique" || item.Rarity == "gem") && item.Name != "" {
		name = item.Name
	}
	name = strings.Join(strings.Fields(name), "_")
	if name == "" {
		return ""
	}
	return "https://poe2db.tw/kr/" + url.PathEscape(name)
}

func allowedDBURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "poe2db.tw" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	parts := strings.Split(u.Path, "/")
	if len(parts) != 3 || (parts[1] != "kr" && parts[1] != "us") {
		return false
	}
	return parts[2] != "." && parts[2] != ".." && !strings.ContainsAny(parts[2], "\\\r\n")
}

func (s *QuickLinkService) openItemDB(item overlay.Item) error {
	raw := itemDBURL(item)
	if !allowedDBURL(raw) {
		return errors.New(i18n.T("links.failed"))
	}
	return s.openPage(raw)
}

// OpenCardItemDB uses the displayed item, including a unique selected on the card.
func (s *QuickLinkService) OpenCardItemDB(rarity, name, base string) error {
	return s.openItemDB(overlay.Item{Rarity: rarity, Name: name, BaseType: base})
}

func (s *QuickLinkService) subscribeQuickLinks(store settingsAccess) {
	store.Subscribe(func(old, next overlay.Settings) {
		if !slices.Equal(old.CustomLinks, next.CustomLinks) {
			s.refresh()
		}
	})
}

func (s *AppService) openItemDB(item overlay.Item) error { return s.links.openItemDB(item) }
