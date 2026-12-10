package overlay

import (
	"net/url"
	"strings"
	"unicode"
)

type QuickLink struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url"`
}

func ValidLinkURL(raw string) bool {
	if strings.ContainsRune(raw, '\\') || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func ValidCustomLinks(links []QuickLink) bool {
	seen := map[string]bool{}
	for _, link := range links {
		if !strings.HasPrefix(link.ID, "custom-") || len(link.ID) == len("custom-") || seen[link.ID] || strings.TrimSpace(link.Label) == "" || !ValidLinkURL(link.URL) {
			return false
		}
		seen[link.ID] = true
	}
	return true
}
