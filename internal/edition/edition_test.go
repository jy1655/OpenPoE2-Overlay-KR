package edition_test

import (
	"net/http"
	"testing"

	"poe2filter/internal/edition"
)

func TestMarkets(t *testing.T) {
	for _, tc := range []struct {
		ed                                                               edition.Edition
		id, host, session, history, label, name, page, language, listing string
	}{
		{edition.Kakao(), "kakao", "poe.kakaogames.com", "kakao.session", "kakao", "trade", "카카오게임즈", "", "ko", "poe.kakaogames.com"},
		{edition.International(), "international", "www.pathofexile.com", "pathofexile.session", "", "global", "국제판", "https://www.pathofexile.com/trade2", "de", "de.pathofexile.com"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			ed := tc.ed
			origin := "https://" + tc.host
			page := origin + "/trade2/search/poe2/Test%20League/abc"
			link, label := ed.QuickLink()
			for _, v := range []struct{ field, got, want string }{
				{"id", ed.ID(), tc.id}, {"host", ed.Host(), tc.host}, {"api", ed.APIBase(), origin + "/api/trade2"},
				{"search", ed.SearchURL("Test League", "abc"), page}, {"live", ed.LiveURL("Test League", "abc"), page + "/live"},
				{"socket", ed.SocketURL("Test League", "abc"), "wss://" + tc.host + "/api/trade2/live/poe2/Test%20League/abc"},
				{"session", ed.SessionKey(), tc.session}, {"cookie", ed.CookieDomain(), tc.host}, {"history", ed.HistoryDir(), tc.history},
				{"observation", ed.ObservationLabel(), tc.id}, {"link", link, origin + "/trade2"}, {"label", label, tc.label},
				{"display", ed.DisplayName(), tc.name}, {"browser link", ed.BrowserLinkPage(), tc.page},
				{"listing language", ed.TradeLanguage("de"), tc.language}, {"localized listing", ed.ListingHost("de.pathofexile.com"), tc.listing},
				{"default listing", ed.ListingHost(""), tc.host},
			} {
				if v.got != v.want {
					t.Errorf("%s = %q, want %q", v.field, v.got, v.want)
				}
			}
			first, _ := http.NewRequest("GET", origin, nil)
			for _, dest := range []string{origin + "/next", "http://" + tc.host, "https://other.example"} {
				next, _ := http.NewRequest("GET", dest, nil)
				err := ed.CheckRedirect(next, []*http.Request{first})
				if dest == origin+"/next" && err != nil || dest != origin+"/next" && err != http.ErrUseLastResponse {
					t.Errorf("redirect to %s: %v", dest, err)
				}
			}
		})
	}
}

func TestResolve(t *testing.T) {
	for _, tc := range []struct {
		setting string
		want    [3]string
	}{
		{"auto", [3]string{"kakao", "kakao", "international"}},
		{"kakao", [3]string{"kakao", "kakao", "kakao"}},
		{"international", [3]string{"international", "international", "international"}},
		{"", [3]string{"kakao", "kakao", "international"}},
	} {
		for i, observed := range []string{"", "kakao", "international"} {
			if got := edition.Resolve(tc.setting, observed).ID(); got != tc.want[i] {
				t.Errorf("Resolve(%q,%q)=%q, want %q", tc.setting, observed, got, tc.want[i])
			}
		}
	}
}
