package guides

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var shareIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{3,64}$`)

// ShareRawURL turns a build share link into the address of its export code:
// pobb.in/<id> -> pobb.in/<id>/raw, poe.ninja/<game>/pob/<id> ->
// poe.ninja/<game>/pob/raw/<id>. ok is false for anything else, so only
// those two sites are ever asked.
func ShareRawURL(link string) (raw string, ok bool) {
	s := strings.TrimSpace(link)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch host {
	case "pobb.in":
		// pobb.in/<id>, pobb.in/<id>/raw, pobb.in/u/<user>/<id>
		if len(parts) > 0 && parts[len(parts)-1] == "raw" {
			parts = parts[:len(parts)-1]
		}
		if len(parts) == 3 && parts[0] == "u" {
			parts = parts[2:]
		}
		if len(parts) != 1 || !shareIDRE.MatchString(parts[0]) {
			return "", false
		}
		return "https://pobb.in/" + parts[0] + "/raw", true
	case "poe.ninja":
		// poe.ninja/poe2/pob/<id>, poe.ninja/poe2/pob/raw/<id>, poe.ninja/pob/<id>
		game := "poe2"
		if len(parts) > 0 && (parts[0] == "poe1" || parts[0] == "poe2") {
			game, parts = parts[0], parts[1:]
		}
		if len(parts) == 3 && parts[1] == "raw" {
			parts = []string{parts[0], parts[2]}
		}
		if len(parts) != 2 || parts[0] != "pob" || !shareIDRE.MatchString(parts[1]) {
			return "", false
		}
		return "https://poe.ninja/" + game + "/pob/raw/" + parts[1], true
	}
	return "", false
}

// LoadBuildXML reads what the user gave: a share link, an export code, the
// XML itself, or the path of a saved .xml build.
func (f *Fetcher) LoadBuildXML(ctx context.Context, input string) ([]byte, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return nil, errors.New("empty input")
	}
	if strings.HasPrefix(s, "<") {
		return []byte(s), nil
	}
	if strings.EqualFold(filepath.Ext(s), ".xml") && !strings.Contains(s, "://") {
		if info, err := os.Stat(s); err == nil && !info.IsDir() {
			if info.Size() > maxBuildXML {
				return nil, errors.New("build file is too large")
			}
			return os.ReadFile(s)
		}
		return nil, errors.New("build file not found")
	}
	if strings.Contains(s, "pobb.in") || strings.Contains(s, "poe.ninja") || strings.Contains(s, "://") {
		raw, ok := ShareRawURL(s)
		if !ok {
			return nil, errors.New("unsupported link: use a pobb.in or poe.ninja PoB link")
		}
		body, err := f.get(ctx, raw, "text/plain")
		if err != nil {
			return nil, err
		}
		return DecodePoBCode(string(body))
	}
	return DecodePoBCode(s)
}
