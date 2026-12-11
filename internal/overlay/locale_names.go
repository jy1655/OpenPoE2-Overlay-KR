package overlay

import glossary "poe2filter/docs/ko"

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
