package app

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/session"
	"poe2filter/internal/trade"
)

type kakaoAccountFixture struct {
	lookups int
}

func (f *kakaoAccountFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != edition.Kakao().Host() || req.Header.Get("Cookie") != "POESESSID="+fakeSession {
		return nil, fmt.Errorf("unexpected Kakao probe destination or credential")
	}
	var body string
	switch req.URL.Path {
	case "/api/trade2/history/Test":
		body = `{"result":[]}`
	case "/my-account":
		f.lookups++
		body = `<div id="statusBar"><a href="/my-account">카카오#1234</a></div>`
	default:
		return nil, fmt.Errorf("unexpected probe path")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestKakaoLinkAndLegacyPublishLookup(t *testing.T) {
	fixture := &kakaoAccountFixture{}
	original := http.DefaultTransport
	http.DefaultTransport = fixture
	t.Cleanup(func() { http.DefaultTransport = original })
	s := &AppService{
		overlayClient: trade.NewInteractiveClient(edition.Kakao(), "Test", 1),
		kakaoSession:  session.NewKakao(t.TempDir()),
		sales:         &TradeService{settings: &settingsStore{}},
	}
	if err := s.SaveKakaoSession(fakeSession); err != nil {
		t.Fatal(err)
	}
	if s.kakaoSession.AccountName() != "카카오#1234" || fixture.lookups != 1 {
		t.Fatal("link did not retain the authenticated Kakao identity")
	}
	if err := s.kakaoSession.Save(fakeSession); err != nil {
		t.Fatal(err)
	}
	if got := s.publishingAccount(); got != "카카오#1234" {
		t.Fatalf("old cookie-only Kakao session author = %q", got)
	}
	if s.publishingAccount() != "카카오#1234" || fixture.lookups != 2 {
		t.Fatal("legacy session did not retain the resolved name")
	}
}

func TestPublishAccountFollowsEdition(t *testing.T) {
	s := newAppService(Meta{DataDir: t.TempDir()})
	s.editions.Update("kakao", "")
	if err := s.kakaoSession.SaveAccount(fakeSession, "카카오#1234"); err != nil {
		t.Fatal(err)
	}
	if got := s.profiles.accountName(); got != "카카오#1234" {
		t.Errorf("Kakao-only author = %q", got)
	}
	if err := s.session.SaveAccount(fakeSession, "International#5678"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ edition, author string }{{"international", "International#5678"}, {"kakao", "카카오#1234"}} {
		s.editions.Update(tc.edition, "")
		if got := s.profiles.accountName(); got != tc.author {
			t.Errorf("%s author = %q, want %q", tc.edition, got, tc.author)
		}
	}
}

func TestAccountBarName(t *testing.T) {
	page, err := url.Parse("https://poe.kakaogames.com/my-account")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, markup, want string }{
		{"signed in", `<a href="/account/view-profile/Other">Other</a><div id="statusBar"><a href="#menu">Menu</a><a href="https://example.com/my-account">Other</a><a href="/my-account"><strong>카카오</strong>#1234</a></div>`, "카카오#1234"},
		{"signed out", `<div id="statusBar"><div class="row2 loggedOut"><a href="/my-account">내 계정</a></div></div>`, ""},
		{"profile link", `<div id="statusBar"><a href="https://poe.kakaogames.com/account/view-profile/Example-1234">Example#1234</a></div>`, "Example#1234"},
		{"other player", `<div id="statusBar"></div><a href="/account/view-profile/Other">Other</a>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := accountBarName(strings.NewReader(tc.markup), page); got != tc.want {
				t.Errorf("account name %q, want %q", got, tc.want)
			}
		})
	}
}
