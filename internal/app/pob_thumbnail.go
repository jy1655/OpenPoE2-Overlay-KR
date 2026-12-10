package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"poe2filter/internal/useragent"
)

const (
	thumbnailBytes = 1 << 20
	thumbnailEdge  = 96
	thumbnailCount = 64
)

func itemArtURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	// Trade responses can contain a root-relative official asset path.
	if u.Scheme == "" && u.Host == "" && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") {
		u.Scheme, u.Host = "https", "web.poecdn.com"
	}
	if u.Scheme != "https" || !strings.EqualFold(u.Host, "web.poecdn.com") || u.User != nil {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

var itemArtClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || itemArtURL(req.URL.String()) == "" {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// ItemThumbnail only returns local, size-limited image data to the webview.
// A missing or unavailable asset leaves the card's rarity placeholder in place.
func (s *PoBService) ItemThumbnail(ctx context.Context, raw string) string {
	return s.thumbnails.get(ctx, itemArtClient, raw)
}

type itemThumbnailCache struct {
	mu      sync.Mutex
	entries []struct{ url, data string }
	pending map[string]*thumbnailFetch
}

type thumbnailFetch struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	data    string
}

func (c *itemThumbnailCache) get(ctx context.Context, client *http.Client, raw string) string {
	u := itemArtURL(raw)
	if u == "" || ctx.Err() != nil {
		return ""
	}
	c.mu.Lock()
	for _, entry := range c.entries {
		if entry.url == u {
			c.mu.Unlock()
			return entry.data
		}
	}
	fetch := c.pending[u]
	if fetch == nil {
		if c.pending == nil {
			c.pending = make(map[string]*thumbnailFetch)
		}
		// Each tooltip can leave independently. Cancel the download when its last waiter leaves.
		fetchCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		fetch = &thumbnailFetch{done: make(chan struct{}), cancel: cancel}
		c.pending[u] = fetch
		go c.fetch(fetchCtx, client, u, fetch)
	}
	fetch.waiters++
	c.mu.Unlock()

	select {
	case <-fetch.done:
		return fetch.data
	case <-ctx.Done():
		c.mu.Lock()
		fetch.waiters--
		if fetch.waiters == 0 && c.pending[u] == fetch {
			delete(c.pending, u)
			fetch.cancel()
		}
		c.mu.Unlock()
		return ""
	}
}

func (c *itemThumbnailCache) fetch(ctx context.Context, client *http.Client, u string, fetch *thumbnailFetch) {
	defer fetch.cancel()
	data := downloadThumbnail(ctx, client, u)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending[u] == fetch {
		delete(c.pending, u)
		if data != "" {
			if len(c.entries) == thumbnailCount {
				c.entries = c.entries[1:]
			}
			c.entries = append(c.entries, struct{ url, data string }{u, data})
		}
	}
	fetch.data = data
	close(fetch.done)
}

func downloadThumbnail(ctx context.Context, client *http.Client, u string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", useragent.Value())
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > thumbnailBytes {
		return ""
	}
	rawImage, err := io.ReadAll(io.LimitReader(resp.Body, thumbnailBytes+1))
	if err != nil || len(rawImage) > thumbnailBytes {
		return ""
	}
	return makeItemThumbnail(rawImage)
}

func makeItemThumbnail(data []byte) string {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return ""
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	if size := max(cfg.Width, cfg.Height); size > thumbnailEdge {
		dst := image.NewNRGBA(image.Rect(0, 0, max(1, cfg.Width*thumbnailEdge/size), max(1, cfg.Height*thumbnailEdge/size)))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		src = dst
	}
	var buf bytes.Buffer
	if png.Encode(&buf, src) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
