package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

type thumbnailTransport func(*http.Request) (*http.Response, error)

func (f thumbnailTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func thumbnailPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestItemThumbnail(t *testing.T) {
	client := *itemArtClient
	data := thumbnailPNG(t, 128, 256)
	calls := 0
	client.Transport = thumbnailTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != "https://web.poecdn.com/image/item.png" {
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	var cache itemThumbnailCache
	art := cache.get(t.Context(), &client, "/image/item.png")
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(art, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(decoded))
	if err != nil || img.Bounds().Size() != image.Pt(48, 96) {
		t.Fatalf("thumbnail %v, %v", img, err)
	}
	if cached := cache.get(t.Context(), &client, "https://web.poecdn.com/image/item.png"); cached != art || calls != 1 {
		t.Fatal("cached thumbnail missed")
	}
}

func TestThumbnailRejectsForeignHostAndRedirect(t *testing.T) {
	for _, raw := range []string{"http://web.poecdn.com/a", "https://web.poecdn.com.example/a", "https://name@web.poecdn.com/a", "https://web.poecdn.com:8443/a", "//example.com/a", "data:image/png;base64,abc"} {
		if itemArtURL(raw) != "" {
			t.Errorf("accepted %q", raw)
		}
	}
	client := *itemArtClient
	calls := 0
	client.Transport = thumbnailTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "web.poecdn.com" {
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.com/item.png"}}, Body: http.NoBody}, nil
	})
	var cache itemThumbnailCache
	if cache.get(t.Context(), &client, "/a") != "" || calls != 1 {
		t.Fatal("redirect left the CDN")
	}
}

func TestThumbnailLimitsAndRetry(t *testing.T) {
	normal := thumbnailPNG(t, 1, 1)
	for _, data := range [][]byte{append(append([]byte{}, normal...), make([]byte, thumbnailBytes)...), thumbnailPNG(t, 2049, 1), []byte("<svg/>")} {
		client := *itemArtClient
		client.Transport = thumbnailTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(bytes.NewReader(data))}, nil
		})
		var cache itemThumbnailCache
		if cache.get(t.Context(), &client, "/item") != "" {
			t.Fatal("invalid image accepted")
		}
		data = normal
		if cache.get(t.Context(), &client, "/item") == "" {
			t.Fatal("failed download prevented retry")
		}
	}
}
