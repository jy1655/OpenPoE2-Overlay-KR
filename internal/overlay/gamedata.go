package overlay

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"poe2filter/internal/datapack"
)

// Tables a game-data pack can bring without a new version of the app: the
// Runeshape recipe table and the game-language tables. Each one replaces the
// built-in one only when its "built" time is newer; a language the app does
// not have is taken as it is, so a new game language (Turkish in 1.0) needs
// only its table: the item text names its language itself (DetectLocale),
// the game's config names it for screen reading (the app's gameLanguage),
// and the table may carry its trade site and Windows recognizer language.

var downloadedRecipes atomic.Pointer[[]RuneRecipe]

// runeshapeBuiltIn is the table a pack's Runeshape table must be newer than:
// the fork's signed data pack's when it reads (as embeddedRecipes takes it),
// otherwise the embedded one. The language tables get the same from
// embeddedLocaleFiles. A variable for tests.
var runeshapeBuiltIn = func() []byte {
	if packed := datapack.Bytes("internal/overlay/data/runeshape.json", nil); packed != nil {
		if recipes, err := parseRuneshape(packed); err == nil && len(recipes) > 0 {
			return packed
		}
	}
	return runeshapeJSON
}

// downloadedLocales are the pack's language tables (guarded by localesMu).
var downloadedLocales map[string]localeFile

// builtTime reads a table's "built" ("2026-10-08" or an RFC 3339 time).
func builtTime(raw []byte) time.Time {
	var head struct {
		Built string `json:"built"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if t, err := time.Parse(layout, head.Built); err == nil {
			return t
		}
	}
	return time.Time{}
}

// UseRuneshape puts a pack's Runeshape table in place when it is readable,
// has recipes and is newer than the built-in one; nil goes back to the
// built-in table (runeshapeBuiltIn). It tells whether the pack's table is in use.
func UseRuneshape(raw []byte) (bool, error) {
	if raw == nil {
		downloadedRecipes.Store(nil)
		return false, nil
	}
	recipes, err := parseRuneshape(raw)
	if err != nil {
		downloadedRecipes.Store(nil)
		return false, fmt.Errorf("runeshape.json: %w", err)
	}
	if len(recipes) == 0 {
		downloadedRecipes.Store(nil)
		return false, fmt.Errorf("runeshape.json: no recipes")
	}
	if !builtTime(raw).After(builtTime(runeshapeBuiltIn())) {
		downloadedRecipes.Store(nil)
		return false, nil
	}
	downloadedRecipes.Store(&recipes)
	return true, nil
}

// UseLocaleFiles takes a pack's language tables (by file contents); nil or
// empty goes back to the built-in tables. It returns the languages whose
// pack table is in use.
func UseLocaleFiles(files [][]byte) ([]string, error) {
	taken := map[string]localeFile{}
	var bad []string
	builtIn := embeddedLocaleFiles()
	for _, raw := range files {
		f, err := parseLocaleFile(raw)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		if f.Lang == "ko" {
			// The Korean table is the fork's own: the glossary and the names
			// sent to the Kakao trade site are checked against it.
			continue
		}
		if old, ok := builtIn[f.Lang]; ok && !builtTime(raw).After(parseBuilt(old.Built)) {
			continue
		}
		taken[f.Lang] = f
	}
	localesMu.Lock()
	downloadedLocales = taken
	locales = nil // made again on the next Locales()
	localesMu.Unlock()
	langs := make([]string, 0, len(taken))
	for lang := range taken {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	if len(bad) > 0 {
		return langs, fmt.Errorf("language tables: %s", strings.Join(bad, "; "))
	}
	return langs, nil
}

func parseBuilt(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// buildLocales is the built-in tables with the pack's ones over them
// (localesMu held).
func buildLocales(extra map[string]localeFile) []*Locale {
	files := map[string]localeFile{}
	for lang, f := range embeddedLocaleFiles() {
		files[lang] = f
	}
	for lang, f := range extra {
		files[lang] = f
	}
	langs := make([]string, 0, len(files))
	for lang := range files {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	out := make([]*Locale, 0, len(langs))
	for _, lang := range langs {
		l := newLocale(files[lang])
		if lang == "ko" {
			l.addTradeNames(koreanTradeItems())
		}
		out = append(out, l)
	}
	return out
}

// TradeHostFor is the trade site edition of a game language: a table may
// name it ("trade_host"), otherwise the known ones (TradeHosts).
func TradeHostFor(lang string) string {
	if l := LocaleByLang(lang); l != nil && l.tradeHost != "" {
		return l.tradeHost
	}
	return TradeHosts[lang]
}

// OCRTagFor is the Windows recognizer language of a game language: a table
// may name it ("ocr_tag"), otherwise the known ones (OCRTags).
func OCRTagFor(lang string) string {
	if l := LocaleByLang(lang); l != nil && l.ocrTag != "" {
		return l.ocrTag
	}
	return OCRTags[lang]
}
