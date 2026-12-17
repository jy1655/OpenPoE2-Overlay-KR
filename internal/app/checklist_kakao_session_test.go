package app

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/session"
	"poe2filter/internal/trade"
)

// kakaoCheck answers the two pages SaveKakaoSession reads on the Kakao site;
// accept says whether the site takes the session.
type kakaoCheck struct{ accept bool }

func (k *kakaoCheck) RoundTrip(req *http.Request) (*http.Response, error) {
	status, body := http.StatusUnauthorized, `{"error":{"code":8,"message":"Unauthorized"}}`
	if req.URL.Host != edition.Kakao().Host() {
		status, body = http.StatusBadGateway, ""
	} else if k.accept {
		status, body = http.StatusOK, `{"result":[]}`
		if req.URL.Path == "/my-account" {
			body = `<div id="statusBar"><a href="/my-account">카카오#1234</a></div>`
		}
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

// Settings → Account: a POESESSID the Kakao site refuses is not kept; one it
// takes is kept with the account name and signs the trade client in; delete
// removes both.
func TestKakaoSessionIsKeptOnlyAfterTheSiteTakesItAndDeleted(t *testing.T) {
	site := &kakaoCheck{}
	original := http.DefaultTransport
	http.DefaultTransport = site
	t.Cleanup(func() { http.DefaultTransport = original })
	dir := t.TempDir()
	s := &AppService{
		overlayClient: trade.NewInteractiveClient(edition.Kakao(), "Test", 1),
		kakaoSession:  session.NewKakao(dir),
		sales:         &TradeService{settings: &settingsStore{}},
	}
	if err := s.SaveKakaoSession("short"); err == nil {
		t.Fatal("a value that is no POESESSID was accepted")
	}
	if err := s.SaveKakaoSession(fakeSession); err == nil {
		t.Fatal("a session the site refused was accepted")
	}
	if s.kakaoSession.Load() != "" || session.NewKakao(dir).Load() != "" || s.overlayClient.SignedIn() {
		t.Fatal("a refused session was kept")
	}
	site.accept = true
	if err := s.SaveKakaoSession(fakeSession); err != nil {
		t.Fatal(err)
	}
	stored := session.NewKakao(dir)
	if stored.Load() != fakeSession || stored.AccountName() != "카카오#1234" || !s.overlayClient.SignedIn() {
		t.Fatal("an accepted session was not kept with its account")
	}
	if err := s.ClearKakaoSession(); err != nil {
		t.Fatal(err)
	}
	stored = session.NewKakao(dir)
	if stored.Load() != "" || stored.AccountName() != "" || s.overlayClient.SignedIn() {
		t.Fatal("delete left the session behind")
	}
}
