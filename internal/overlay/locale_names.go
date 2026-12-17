package overlay

import (
	"sort"
	"strings"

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
// The trade site also renames items between the table's updates ("룬벼림 고통
// 재킷" is now "룬벼림 청산인 재킷"). Both names are then read, with
// Entry.Was for a game client that still shows the old one; the table's stays
// the one shown, KakaoSearchName gives the search the trade site's.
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
		if e.Kind == "base" && e.Group != "gem" {
			l.englishBases = append(l.englishBases, en)
		}
		if e.KO == "" {
			continue
		}
		if e.Group == "gem" {
			l.addTradeGem(en, e, items)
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
			kind := e.Category
			if known, ok := l.items[key]; ok {
				// The table has caught up with the trade site's name; the
				// ones before it are still read, as this item only.
				if known.en != en || len(e.Was) == 0 {
					continue
				}
				kind = known.category
			}
			if kind == "" {
				kind = l.items[strings.ToLower(l.itemByEnglish[en])].category
			}
			for _, prefix := range []string{"Runeforged ", "Runemastered "} {
				if plain, ok := strings.CutPrefix(en, prefix); ok && kind == "" {
					kind = l.items[strings.ToLower(l.itemByEnglish[plain])].category
				}
			}
			for _, name := range append([]string{e.KO}, e.Was...) {
				key := strings.ToLower(name)
				if _, ok := l.items[key]; ok {
					continue
				}
				l.items[key] = localName{en, kind}
				l.itemNames[key] = name
				l.itemsByLength = append(l.itemsByLength, key)
				added = true
			}
		default:
			continue
		}
		// A table without a translation has the English name there.
		if old := l.itemByEnglish[en]; old == "" || old == en {
			l.itemByEnglish[en] = e.KO
		}
	}
	if added {
		sort.Slice(l.itemsByLength, func(i, j int) bool { return len(l.itemsByLength[i]) > len(l.itemsByLength[j]) })
	}
}

// addTradeGem gives the table a gem's trade site name that it lacks. Every
// gem without a name of its own in the table is a support gem (the trade
// lists do not tell the two apart; build/glossary/position-pairs.json does).
//
// Two gems the table calls the same are told apart once the trade site does:
// the name is then the gem's the site still gives it to.
//
// A name the gem had before (Entry.Was) is read too, unless another gem has it.
func (l *Locale) addTradeGem(en string, e glossary.Entry, items map[string]glossary.Entry) {
	key := strings.ToLower(e.KO)
	defer func() {
		now, ok := l.gems[key]
		for _, name := range e.Was {
			was := strings.ToLower(name)
			if _, taken := l.gems[was]; ok && now.en == en && !taken {
				l.gems[was], l.gemNames[was] = now, name
			}
		}
	}()
	if old, ok := l.gems[key]; ok {
		if now := items[old.en].KO; old.en == en || now == "" || strings.ToLower(now) == key || e.Category == "" {
			return
		}
		l.gemByEnglish[old.en] = items[old.en].KO
		delete(l.gemsShared, key)
	}
	kind := e.Category
	if old := l.gemByEnglish[en]; kind == "" && old != "" {
		kind = l.gems[strings.ToLower(old)].category
	}
	l.gems[key] = localName{en, kind}
	l.gemNames[key] = e.KO
	if l.gemByEnglish[en] == "" {
		l.gemByEnglish[en] = e.KO
	}
}

// englishBases are the English base names the Korean table and the trade
// sites' pairs know (Locale.englishBases): what magicBase can still find
// when the trade item list on disk is older than the game.
func englishBases() []string {
	if l := LocaleByLang("ko"); l != nil {
		return l.englishBases
	}
	return nil
}

// ItemDisplayName is this language's name of an English base type or unique
// item name, or the English name when the tables lack it.
func (l *Locale) ItemDisplayName(english string) string {
	if l != nil && l.itemByEnglish[english] != "" {
		return l.itemByEnglish[english]
	}
	return english
}

// DisplayNames are this language's names of the given English names that it
// has, as the game shows them. NamesFor gives every name a name is read as.
func (l *Locale) DisplayNames(english ...string) []string {
	var out []string
	for _, en := range english {
		if name := l.ItemDisplayName(en); en != "" && name != en {
			out = append(out, name)
		}
	}
	return out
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
