package trade

import "strings"

// The trade site serves the same searches on a Korean host: a search ID is a
// compressed encoding of the query, so www and kr open the same results.
const (
	globalSearchPrefix = "https://www.pathofexile.com/trade2/search/poe2/"
	koreanSearchPrefix = "https://kr.pathofexile.com/trade2/search/poe2/"
)

// IsSearchURL reports whether rawURL is a trade search page on either host.
func IsSearchURL(rawURL string) bool {
	return strings.HasPrefix(rawURL, globalSearchPrefix) || strings.HasPrefix(rawURL, koreanSearchPrefix)
}

// SiteURL moves a trade search page to the Korean host when korean is true,
// and back to the global host otherwise. Other URLs are returned unchanged.
func SiteURL(rawURL string, korean bool) string {
	from, to := koreanSearchPrefix, globalSearchPrefix
	if korean {
		from, to = globalSearchPrefix, koreanSearchPrefix
	}
	if strings.HasPrefix(rawURL, from) {
		return to + strings.TrimPrefix(rawURL, from)
	}
	return rawURL
}
