package overlay

import (
	"sort"
	"strings"
	"sync"

	glossary "poe2filter/docs/ko"
)

// koreanTradeItems are the glossary's item names, English to Korean.
func koreanTradeItems() map[string]glossary.Entry { return glossary.Load().Items }

// addTradeNames gives the Korean table the base and unique names the two
// trade sites pair (docs/ko/glossary.json) and the game-language table
// lacks: a patch's new items reach the trade sites before the table. Without
// its base, a magic item's whole name went to the search as the base type
// ("Unknown item base type"), or the longest known base inside it did, which
// is another item. A base's kind is the glossary's, else that of the base it
// is a crafted variant of ("Runeforged Aegis Buckler" from "Aegis Buckler");
// one with neither has no kind, and its item class line stays as copied.
//
// A unique the table knows under an English name the trade site no longer
// uses ("Brynabas", now "Byrnabas") takes the trade site's: that is the name
// a search needs. Only where the glossary pairs the Korean name with one
// English name, and the table's is none of the glossary's.
func (l *Locale) addTradeNames(items map[string]glossary.Entry) {
	english := map[string][]string{} // Korean unique name -> its English names
	for en, e := range items {
		if e.Kind == "unique" {
			english[strings.ToLower(e.KO)] = append(english[strings.ToLower(e.KO)], en)
		}
	}
	added := false
	for en, e := range items {
		key := strings.ToLower(e.KO)
		if e.KO == "" || e.Group == "gem" || l.itemByEnglish[en] != "" {
			continue
		}
		switch e.Kind {
		case "unique":
			if old, ok := l.uniques[key]; ok {
				if _, current := items[old.en]; current || len(english[key]) != 1 {
					continue
				}
				old.en = en
				l.uniques[key] = old
			} else {
				l.uniques[key] = localName{en: en}
			}
		case "base":
			if _, ok := l.items[key]; ok {
				continue
			}
			kind := e.Category
			for _, prefix := range []string{"Runeforged ", "Runemastered "} {
				if plain, ok := strings.CutPrefix(en, prefix); ok && kind == "" {
					kind = l.items[strings.ToLower(l.itemByEnglish[plain])].category
				}
			}
			l.items[key] = localName{en, kind}
			l.itemNames[key] = e.KO
			l.itemsByLength = append(l.itemsByLength, key)
			added = true
		default:
			continue
		}
		l.itemByEnglish[en] = e.KO
	}
	if added {
		sort.Slice(l.itemsByLength, func(i, j int) bool { return len(l.itemsByLength[i]) > len(l.itemsByLength[j]) })
	}
}

// englishBases are the English base names the Korean table knows, the trade
// sites' newer ones included (addTradeNames): what magicBase can still find
// when the trade item list on disk is older than the game.
var englishBases = sync.OnceValue(func() []string {
	l := LocaleByLang("ko")
	if l == nil {
		return nil
	}
	out := make([]string, 0, len(l.items))
	for _, n := range l.items {
		out = append(out, n.en)
	}
	return out
})

// ItemDisplayName is this language's name of an English base type or unique
// item name, or the English name when the tables lack it.
func (l *Locale) ItemDisplayName(english string) string {
	if l != nil && l.itemByEnglish[english] != "" {
		return l.itemByEnglish[english]
	}
	return english
}

// KakaoSearchName uses the trade site's Korean spelling, then the game's tables
// for names absent from the paired trade catalogs.
func KakaoSearchName(name string) string {
	terms := glossary.Load()
	if ko := terms.Items[name].KO; ko != "" {
		return ko
	}
	if ko := terms.Currency[name].KO; ko != "" {
		return ko
	}
	l := LocaleByLang("ko")
	if ko := l.ItemDisplayName(name); ko != name {
		return ko
	}
	return l.GemDisplayName(name)
}

// GemEnglishNames maps every gem's local name to its English name and tells
// which are support gems.
func (l *Locale) GemEnglishNames() (english map[string]string, support map[string]bool) {
	english, support = map[string]string{}, map[string]bool{}
	if l == nil {
		return
	}
	for key, g := range l.gems {
		local := l.gemNames[key]
		english[local] = g.en
		if g.category == "Support Skill Gem" {
			support[local] = true
			support[g.en] = true
		}
	}
	return
}
