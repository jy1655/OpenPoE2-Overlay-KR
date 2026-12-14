package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/gamedata"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

// setupGameLanguages connects the game language tables to the item reader
// (the trade catalog in that language, fetched once a day like the English
// one) and to the trade results (listings fetched in the item's language).
func (s *AppService) setupGameLanguages() {
	overlay.LocaleCatalog = func(lang string) (overlay.Catalog, error) {
		// A language with no trade site edition: its table words the
		// modifiers itself, over the English catalog; nothing is fetched.
		if loc := overlay.LocaleByLang(lang); loc != nil && overlay.TradeHostFor(lang) == "" {
			if !loc.HasOwnStats() {
				return overlay.Catalog{}, nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			english, err := s.overlayCatalog.Load(ctx)
			if err != nil {
				return overlay.Catalog{}, err
			}
			return loc.OwnCatalog(english), nil
		}
		s.localeMu.Lock()
		store := s.localeCatalogs[lang]
		if store == nil {
			store = overlay.NewLocaleCatalogStore(s.meta.DataDir, lang)
			store.FetchAgainFor(s.meta.Version)
			if s.localeCatalogs == nil {
				s.localeCatalogs = map[string]*overlay.CatalogStore{}
			}
			s.localeCatalogs[lang] = store
		}
		s.localeMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return store.Load(ctx)
	}
	registerTradeLanguages()
	// The game's language is known from its config before any item is
	// copied: its catalog (a download when missing or a day old) and lookup
	// tables are made ready now, not on the first price check.
	go func() {
		loc := overlay.LocaleByLang(s.gameLanguage())
		if loc == nil {
			return
		}
		local, err := overlay.LocaleCatalog(loc.Lang)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		english, err := s.overlayCatalog.Load(ctx)
		if err != nil {
			return
		}
		loc.Warm(local, english)
	}()
}

// registerTradeLanguages gives the trade results each game language's site
// and property names; called again when a game-data pack changes the tables.
func registerTradeLanguages() {
	hosts, properties := map[string]string{}, map[string]map[string]string{}
	for _, l := range overlay.Locales() {
		// pathofexile.tw is its own realm: a search made on the international
		// site cannot be fetched there, so those listings stay in English.
		if l.Lang == "zh-Hant" {
			continue
		}
		if host := overlay.TradeHostFor(l.Lang); host != "" {
			hosts[l.Lang] = host
		}
		properties[l.Lang] = l.PropertyNames()
	}
	trade.SetLanguages(hosts, properties)
}

// searchLang remembers the game language of a search, so its next pages
// come in the same language.
func (s *AppService) rememberSearchLang(searchID, lang string) {
	if searchID != "" && lang != "" {
		s.searchLangs.Store(searchID, lang)
	}
}

func (s *AppService) searchLang(searchID string) string {
	if v, ok := s.searchLangs.Load(searchID); ok {
		return v.(string)
	}
	return ""
}

// gameLanguage is the language the game runs in, from its config file
// (Documents\My Games\Path of Exile 2\poe2_production_Config.ini, [LANGUAGE]
// language=…); the edition supplies a fallback when the setting is missing. Item text the game
// copies says its language itself; this is for what is read off the screen.
func (s *AppService) gameLanguage() string {
	fallback := s.overlayClient.Edition().TradeLanguage("")
	dir := filter.GetPoE2GameDir()
	if dir == "" {
		return fallback
	}
	raw, err := os.ReadFile(filepath.Join(dir, "poe2_production_Config.ini"))
	if err != nil {
		return fallback
	}
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(line)
			continue
		}
		if section != "[language]" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "language" {
			return gameLanguageCode(value)
		}
	}
	return fallback
}

// gameLanguageCode turns the config's language value into ours ("" English).
func gameLanguageCode(value string) string {
	v := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
	switch {
	case v == "" || strings.HasPrefix(v, "en"):
		return ""
	case strings.HasPrefix(v, "pt") || v == "br":
		return "pt"
	case strings.HasPrefix(v, "zh") || v == "tw" || v == "cht":
		return "zh-Hant"
	case v == "turkish" || v == "tur":
		return "tr"
	}
	if i := strings.IndexByte(v, '-'); i > 0 {
		v = v[:i]
	}
	return v
}

// screenLocale is the game's language tables for reading the screen (nil for
// English), with the recognizer set to that language.
func (s *AppService) screenLocale() *overlay.Locale {
	loc := overlay.LocaleByLang(s.gameLanguage())
	if loc == nil {
		overlay.SetOCRLanguage("")
		return nil
	}
	overlay.SetOCRLanguage(overlay.OCRTagFor(loc.Lang))
	return loc
}

// englishScreenItem writes the English name into item text read off the
// screen in another language (the line under "Rarity:"), and returns the
// name as the game wrote it ("" when it was already English).
func englishScreenItem(loc *overlay.Locale, text string) (string, string) {
	lines := strings.Split(text, "\n")
	shown := ""
	for i := 0; i+1 < len(lines); i++ {
		if strings.HasPrefix(lines[i], "Rarity:") {
			if en, ok := loc.EnglishName(lines[i+1]); ok {
				shown = lines[i+1]
				lines[i+1] = en
			}
			break
		}
	}
	return strings.Join(lines, "\n"), shown
}

// useGameDataTables puts a game-data pack's Runeshape and language tables in
// place (each only when newer than the app's own; nil goes back to the
// app's) and tells the trade results about the languages.
func useGameDataTables(p *gamedata.Pack) {
	var runeshape []byte
	var langs [][]byte
	if p != nil {
		runeshape, langs = p.Expedition(), p.Locales()
	}
	if used, err := overlay.UseRuneshape(runeshape); err != nil {
		log.Printf("gamedata: %v", err)
	} else if used {
		log.Printf("gamedata: Runeshape table from the pack")
	}
	used, err := overlay.UseLocaleFiles(langs)
	if err != nil {
		log.Printf("gamedata: %v", err)
	}
	if len(used) > 0 {
		log.Printf("gamedata: language tables from the pack: %v", used)
	}
	registerTradeLanguages()
}
