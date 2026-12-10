package overlay

import "sync"

// itemDisplay caches, per locale, the local names of English base types and
// unique items (English -> local as the game writes it).
var itemDisplay sync.Map // *Locale -> map[string]string

// ItemDisplayName is this language's name of an English base type or unique
// item name, or the English name when the tables lack it.
func (l *Locale) ItemDisplayName(english string) string {
	if l == nil || english == "" {
		return english
	}
	names, ok := itemDisplay.Load(l)
	if !ok {
		m := make(map[string]string, len(l.items)+len(l.uniques))
		for local, n := range l.uniques {
			if _, seen := m[n.en]; !seen {
				m[n.en] = local
			}
		}
		// Base types win over a unique of the same English name.
		for local, n := range l.items {
			m[n.en] = l.itemNames[local]
		}
		names, _ = itemDisplay.LoadOrStore(l, m)
	}
	if local := names.(map[string]string)[english]; local != "" {
		return local
	}
	return english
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
