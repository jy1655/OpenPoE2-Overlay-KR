package guides

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// ShopRegexLimit is the length the game's search box takes.
const ShopRegexLimit = 250

// ShopRegex is a search string for the vendor and stash search boxes.
type ShopRegex struct {
	Text    string   `json:"text"`    // what to paste, quotes included; "" when nothing fits
	Terms   []string `json:"terms"`   // the names it searches, in order
	Omitted []string `json:"omitted"` // names left out to stay within the limit
}

// BuildShopRegex searches for the bases of a variant's rare, magic and
// normal items and the names of its uniques, in slot order (weapons and
// armour before charms and jewels), within limit characters. With korean
// the names are the Korean client's when the tables know them.
//
// The marketRegex helper in the frontend builds modifier patterns from the
// trade catalogue; a build's items are named by base, so whole names are
// searched here instead.
func BuildShopRegex(items []Item, korean bool, limit int) ShopRegex {
	if limit <= 2 {
		limit = ShopRegexLimit
	}
	var out ShopRegex
	seen := map[string]bool{}
	var parts []string
	length := 2 // the quotes
	for _, it := range items {
		term := shopTerm(it, korean)
		if term == "" || seen[term] {
			continue
		}
		seen[term] = true
		pat := regexp.QuoteMeta(term)
		add := utf8.RuneCountInString(pat)
		if len(parts) > 0 {
			add++ // the "|"
		}
		if length+add > limit {
			out.Omitted = append(out.Omitted, term)
			continue
		}
		length += add
		parts = append(parts, pat)
		out.Terms = append(out.Terms, term)
	}
	if len(parts) > 0 {
		out.Text = `"` + strings.Join(parts, "|") + `"`
	}
	if out.Terms == nil {
		out.Terms = []string{}
	}
	if out.Omitted == nil {
		out.Omitted = []string{}
	}
	return out
}

func shopTerm(it Item, korean bool) string {
	name, base := it.Name, it.Base
	if korean {
		if it.NameKO != "" {
			name = it.NameKO
		}
		if it.BaseKO != "" {
			base = it.BaseKO
		}
	}
	term := base
	if it.Rarity == "UNIQUE" {
		term = name
	}
	term = strings.TrimSpace(term)
	if !korean {
		// The search ignores case; lower case keeps the string short to read.
		term = strings.ToLower(term)
	}
	// A quote would end the search string.
	return strings.ReplaceAll(term, `"`, "")
}
