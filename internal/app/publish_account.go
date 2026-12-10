package app

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
	"poe2filter/internal/edition"
	"poe2filter/internal/session"
	"poe2filter/internal/useragent"
)

func (s *AppService) publishingAccount() string {
	if s.overlayClient.Edition().ID() != edition.Kakao().ID() {
		return s.session.AccountName()
	}
	s.kakaoSessionMu.Lock()
	defer s.kakaoSessionMu.Unlock()
	if name := s.kakaoSession.AccountName(); name != "" {
		return name
	}
	// Older connections have only a cookie. Resolve their name on demand,
	// keeping the lookup paired with this cookie through relinks and logout.
	value := s.kakaoSession.Load()
	if value == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	name := kakaoAccountName(ctx, value)
	if name != "" {
		_ = s.kakaoSession.SaveAccount(value, name)
	}
	return name
}

func kakaoAccountName(ctx context.Context, value string) string {
	ed := edition.Kakao()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+ed.Host()+"/my-account", nil)
	if err != nil {
		return ""
	}
	req.AddCookie(&http.Cookie{Name: "POESESSID", Value: value})
	req.Header.Set("User-Agent", useragent.Value())
	client := http.Client{CheckRedirect: ed.CheckRedirect}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	return accountBarName(io.LimitReader(resp.Body, 2<<20), req.URL)
}

// Match the signed-in account bar that the International browser link reads.
// Profile links elsewhere on the page can refer to other players.
func accountBarName(r io.Reader, page *url.URL) string {
	doc, err := html.Parse(r)
	if err != nil {
		return ""
	}
	for bar := range doc.Descendants() {
		if htmlAttr(bar, "id") != "statusBar" {
			continue
		}
		for n := range bar.Descendants() {
			if slices.Contains(strings.Fields(htmlAttr(n, "class")), "loggedOut") {
				return ""
			}
		}
		for link := range bar.Descendants() {
			if link.Type != html.ElementNode || link.Data != "a" {
				continue
			}
			ref, err := url.Parse(htmlAttr(link, "href"))
			if err != nil || ref.Path == "" {
				continue
			}
			u := page.ResolveReference(ref)
			if u.Host != page.Host || u.Scheme != page.Scheme {
				continue
			}
			if strings.TrimSuffix(u.Path, "/") != "/my-account" && !strings.HasPrefix(u.Path, "/account/view-profile/") &&
				!strings.HasPrefix(u.Path, "/account/xbox/view-profile/") && !strings.HasPrefix(u.Path, "/account/sony/view-profile/") {
				continue
			}
			var text strings.Builder
			for n := range link.Descendants() {
				if n.Type == html.TextNode {
					text.WriteString(n.Data)
				}
			}
			if name := strings.TrimSpace(text.String()); name != "" && session.ValidAccountName(name) {
				return name
			}
		}
	}
	return ""
}

func htmlAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}
