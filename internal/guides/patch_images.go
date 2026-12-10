package guides

import (
	"bytes"
	"context"
	"errors"
	"html"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"poe2filter/docs/ko"
	"poe2filter/internal/overlay"
)

// Both editions embed these official CDN assets. Use the whole dated path:
// identifiers like "Master1" alone do not identify an ascendancy.
var ascendancyImages = func() map[string]string {
	captions := map[string]string{}
	for _, group := range []struct {
		base, caption string
		parts         string
	}{
		{"2026-12-08/Knight", "듀얼리스트 · 나이트", "12"},
		{"2026-12-10/Master", "듀얼리스트 · 마스터 앳 암즈", "12345"},
		{"2026-12-08/Assassin_Tree_Part", "쉐도우 · 어쌔신", "12"},
		{"2026-12-08/Infiltrator_Part", "쉐도우 · 인필트레이터", "12"},
	} {
		for _, part := range group.parts {
			captions["/public/news/"+group.base+string(part)+".png"] = group.caption
		}
	}
	return captions
}()

func patchImageURL(raw string) *url.URL {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "web.poecdn.com") {
		return nil
	}
	return u
}

var htmlAttr = regexp.MustCompile(`(?i)([^\s=/>]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

func imageAttr(attrs, name string) string {
	for _, attr := range htmlAttr.FindAllStringSubmatch(attrs, -1) {
		if strings.EqualFold(attr[1], name) {
			return html.UnescapeString(attr[2] + attr[3] + attr[4])
		}
	}
	return ""
}

func appendImage(lines []PatchLine, raw, alt, section string) []PatchLine {
	u := patchImageURL(raw)
	if u == nil {
		return lines
	}
	caption := ascendancyImages[u.Path]
	if caption == "" {
		caption = cleanText(alt)
	}
	return append(lines, PatchLine{Kind: "image", Text: caption, ImageURL: u.String(), Section: section})
}

// ReadPatchImage downloads the official image and reads its English text on this PC.
func (s *Service) ReadPatchImage(ctx context.Context, raw string) (string, error) {
	u := patchImageURL(raw)
	if u == nil {
		return "", errors.New("invalid patch image")
	}
	if !overlay.OCRLanguageInstalled("en-US") {
		return "", errors.New("english-ocr-unavailable")
	}
	// Image requests must stay on the official asset host through redirects.
	client := *s.fetch.Client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || patchImageURL(req.URL.String()) == nil {
			return http.ErrUseLastResponse
		}
		return nil
	}
	data, err := s.fetch.getWithClient(ctx, &client, u.String(), "image/*")
	if err != nil {
		return "", err
	}
	return readPatchImage(data)
}

func readPatchImage(data []byte) (string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	// Bound decoded allocations too; compressed file size alone isn't enough.
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 20_000_000 {
		return "", errors.New("patch image too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	// Windows OCR accepts bitmaps up to 4096 pixels across. Preserve the
	// source resolution of small lettering in tall patch-note infographics.
	var text []string
	for top := 0; top < cfg.Height; top += 4096 {
		for left := 0; left < cfg.Width; left += 4096 {
			tile := image.NewRGBA(image.Rect(0, 0, min(4096, cfg.Width-left), min(4096, cfg.Height-top)))
			draw.Draw(tile, tile.Bounds(), img, image.Pt(left, top), draw.Src)
			lines, err := overlay.ReadEnglishImage(tile)
			if err != nil {
				return "", err
			}
			for _, l := range lines {
				text = append(text, patchTerms().translate(l.Text))
			}
		}
	}
	return strings.Join(text, "\n"), nil
}

var patchTerms = sync.OnceValue(func() patchDictionary {
	g := glossary.Load()
	return newPatchDictionary(g.Currency, g.Items, g.Filters, g.Stats)
})

// Prefer the longest matching phrase. A # in trade stats stands for a
// number, which must survive its move into the Korean word order.
type patchDictionary struct {
	terms     map[string]string
	maxTokens int
}

var patchToken = regexp.MustCompile(`[\pL\pN_]+(?:\.[0-9]+)?|[^\s]`)
var patchNumber = regexp.MustCompile(`\b[0-9]+(?:\.[0-9]+)?\b`)

func newPatchDictionary(groups ...map[string]glossary.Entry) patchDictionary {
	d := patchDictionary{terms: map[string]string{}}
	for _, group := range groups {
		for en, entry := range group {
			key := strings.ToLower(cleanText(en))
			if entry.KO == "" || key == "" || d.terms[key] != "" || strings.Count(key, "#") != strings.Count(entry.KO, "#") {
				continue
			}
			d.terms[key] = entry.KO
			d.maxTokens = max(d.maxTokens, len(patchToken.FindAllStringIndex(key, -1)))
		}
	}
	return d
}

func (d patchDictionary) translate(line string) string {
	tokens := patchToken.FindAllStringIndex(line, -1)
	var out strings.Builder
	pos := 0
	for i := 0; i < len(tokens); i++ {
		start := tokens[i][0]
		for end := min(i+d.maxTokens, len(tokens)); end > i; end-- {
			stop := tokens[end-1][1]
			key := strings.ToLower(cleanText(line[start:stop]))
			ko := d.terms[key]
			if ko == "" && strings.IndexAny(key, "0123456789") >= 0 {
				ko = d.terms[patchNumber.ReplaceAllString(key, "#")]
				if ko != "" {
					for _, n := range patchNumber.FindAllString(key, -1) {
						ko = strings.Replace(ko, "#", n, 1)
					}
				}
			}
			if ko != "" {
				out.WriteString(line[pos:start])
				out.WriteString(ko)
				pos = stop
				i = end - 1
				break
			}
		}
	}
	out.WriteString(line[pos:])
	return out.String()
}
