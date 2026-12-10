package app

import "errors"

// Links in the main panel's community row. An empty URL hides its button, so
// a link goes live by filling it in here. OpenPoE2 Overlay KR has no Discord or donation
// page of its own; questions and reports go to the GitHub issues.
const (
	discordURL = ""
	supportURL = ""
	contactURL = "https://github.com/jy1655/OpenPoE2-Overlay-KR/issues"
)

// communityURL returns the fixed address behind a community button, or "" when
// that button is not shown.
func communityURL(kind string) string {
	switch kind {
	case "discord":
		return discordURL
	case "support":
		return supportURL
	case "contact":
		return contactURL
	}
	return ""
}

// CommunityLinks lists the community buttons that have an address, in order.
func (s *AppService) CommunityLinks() []string {
	var out []string
	for _, kind := range []string{"discord", "contact", "support"} {
		if communityURL(kind) != "" {
			out = append(out, kind)
		}
	}
	return out
}

// OpenCommunityLink opens one of the fixed community addresses in the default
// browser. The frontend only names the button; it never supplies a URL.
func (s *AppService) OpenCommunityLink(kind string) error {
	url := communityURL(kind)
	if url == "" {
		return errors.New("unknown community link")
	}
	return s.app.Browser.OpenURL(url)
}
