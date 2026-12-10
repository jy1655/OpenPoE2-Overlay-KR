package trade

import (
	"net/http"
	"strings"
)

func tradeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		return http.ErrUseLastResponse
	}
	return nil
}

// The trade site serves the same searches on a Korean host: a search ID is a
// compressed encoding of the query, so www and Kakao open the same results.
const (
	globalSearchPrefix = "https://www.pathofexile.com/trade2/search/poe2/"
	kakaoSearchPrefix  = "https://" + KakaoHost + "/trade2/search/poe2/"
)

// IsSearchURL reports whether rawURL is a trade search page on either host.
func IsSearchURL(rawURL string) bool {
	return strings.HasPrefix(rawURL, globalSearchPrefix) || strings.HasPrefix(rawURL, kakaoSearchPrefix)
}

// SiteURL moves a trade search page to the Korean host for the Kakao edition,
// and back to the global host otherwise. Other URLs are returned unchanged.
func SiteURL(rawURL string, kakao bool) string {
	from, to := kakaoSearchPrefix, globalSearchPrefix
	if kakao {
		from, to = globalSearchPrefix, kakaoSearchPrefix
	}
	if strings.HasPrefix(rawURL, from) {
		return to + strings.TrimPrefix(rawURL, from)
	}
	return rawURL
}
