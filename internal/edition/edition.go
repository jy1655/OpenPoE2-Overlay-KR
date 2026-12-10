// Package edition defines the two markets supported by the overlay.
package edition

import (
	"net/http"
	"net/url"
	"strings"
)

// Provider can be a fixed market or the application's changing selection.
type Provider interface{ Current() Edition }

type Edition interface {
	Provider
	ID() string
	Host() string
	APIBase() string
	SiteURL(string) string
	SearchURL(league, id string) string
	LiveURL(league, id string) string
	SocketURL(league, id string) string
	SessionKey() string
	CookieDomain() string
	HistoryDir() string
	ObservationLabel() string
	BrowserLinkPage() string
	TradeLanguage(fallback string) string
	ListingHost(localized string) string
	QuickLink() (address, label string)
	DisplayName() string
	CheckRedirect(*http.Request, []*http.Request) error
}

type market struct{ id, host, session, history, label, name string }

func (m market) ID() string                  { return m.id }
func (m market) Host() string                { return m.host }
func (m market) APIBase() string             { return "https://" + m.host + "/api/trade2" }
func (m market) SessionKey() string          { return m.session }
func (m market) CookieDomain() string        { return m.host }
func (m market) HistoryDir() string          { return m.history }
func (m market) ObservationLabel() string    { return m.id }
func (m market) QuickLink() (string, string) { return "https://" + m.host + "/trade2", m.label }
func (m market) DisplayName() string         { return m.name }
func (m market) searchPrefix() string        { return "https://" + m.host + "/trade2/search/poe2/" }
func (m market) SearchURL(league, id string) string {
	return m.searchPrefix() + url.PathEscape(league) + "/" + id
}
func (m market) LiveURL(league, id string) string { return m.SearchURL(league, id) + "/live" }
func (m market) SocketURL(league, id string) string {
	return "wss://" + m.host + "/api/trade2/live/poe2/" + url.PathEscape(league) + "/" + id
}
func (m market) SiteURL(raw string) string {
	for _, other := range []market{kakao.market, international.market} {
		if tail, ok := strings.CutPrefix(raw, other.searchPrefix()); ok {
			return m.searchPrefix() + tail
		}
	}
	return raw
}
func IsSearchURL(raw string) bool {
	return strings.HasPrefix(raw, kakao.searchPrefix()) || strings.HasPrefix(raw, international.searchPrefix())
}
func (market) CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		return http.ErrUseLastResponse
	}
	return nil
}

type kakaoMarket struct{ market }
type internationalMarket struct{ market }

var kakao = kakaoMarket{market{"kakao", "poe.kakaogames.com", "kakao.session", "kakao", "trade", "카카오게임즈"}}
var international = internationalMarket{market{"international", "www.pathofexile.com", "pathofexile.session", "", "global", "국제판"}}

func Kakao() Edition                                             { return kakao }
func International() Edition                                     { return international }
func (m kakaoMarket) Current() Edition                           { return m }
func (m internationalMarket) Current() Edition                   { return m }
func (kakaoMarket) TradeLanguage(string) string                  { return "ko" }
func (internationalMarket) TradeLanguage(fallback string) string { return fallback }
func (m kakaoMarket) ListingHost(string) string                  { return m.host }
func (m internationalMarket) ListingHost(localized string) string {
	if localized != "" {
		return localized
	}
	return m.host
}

// Only the international edition uses the browser extension to link a session.
func (kakaoMarket) BrowserLinkPage() string { return "" }
func (m internationalMarket) BrowserLinkPage() string {
	u, _ := m.QuickLink()
	return u
}

// ForListingHost includes international localized listing hosts.
func ForListingHost(host string) Edition {
	if host == kakao.host {
		return kakao
	}
	return international
}
