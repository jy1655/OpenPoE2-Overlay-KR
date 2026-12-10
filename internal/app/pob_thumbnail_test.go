package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func TestThumbnailSlowMissDoesNotBlockOtherIcons(t *testing.T) {
	var cache itemThumbnailCache
	image := thumbnailPNG(t, 1, 1)
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	client := &http.Client{Transport: thumbnailTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/slow" {
			close(started)
			<-release
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(image))}, nil
	})}
	ctx := t.Context()
	want := cache.get(ctx, client, "/cached")
	if want == "" {
		t.Fatal("could not seed cache")
	}
	go cache.get(ctx, client, "/slow")
	<-started
	for _, path := range []string{"/cached", "/another"} {
		got := make(chan string, 1)
		go func() { got <- cache.get(ctx, client, path) }()
		select {
		case data := <-got:
			if data != want {
				t.Fatalf("unexpected thumbnail for %s", path)
			}
		case <-time.After(time.Second):
			t.Fatalf("slow fetch blocked %s", path)
		}
	}
}

// Signal when the second caller begins waiting on its own cancellation.
type thumbnailWaiterContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (c *thumbnailWaiterContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func TestThumbnailSharedFetchSurvivesOneCancellation(t *testing.T) {
	var cache itemThumbnailCache
	var calls atomic.Int32
	image := thumbnailPNG(t, 1, 1)
	started, release := make(chan struct{}), make(chan struct{})
	var finish sync.Once
	defer finish.Do(func() { close(release) })
	client := &http.Client{Transport: thumbnailTransport(func(req *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(image))}, nil
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	})}
	first, cancel := context.WithCancel(t.Context())
	defer cancel()
	firstResult := make(chan string, 1)
	go func() { firstResult <- cache.get(first, client, "/same") }()
	<-started
	second := &thumbnailWaiterContext{Context: t.Context(), waiting: make(chan struct{})}
	secondResult := make(chan string, 1)
	go func() { secondResult <- cache.get(second, client, "https://web.poecdn.com/same") }()
	select {
	case <-second.waiting:
	case <-time.After(time.Second):
		t.Fatal("second caller could not join the outstanding fetch")
	}
	cancel()
	select {
	case data := <-firstResult:
		if data != "" {
			t.Fatal("cancelled caller received data")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled caller kept waiting")
	}
	finish.Do(func() { close(release) })
	if got := <-secondResult; got == "" || calls.Load() != 1 {
		t.Fatalf("shared fetch failed: empty=%t calls=%d", got == "", calls.Load())
	}
}

func TestItemThumbnail(t *testing.T) {
	client := *itemArtClient
	data := thumbnailPNG(t, 128, 256)
	calls := 0
	client.Transport = thumbnailTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != "https://web.poecdn.com/image/item.png" {
			t.Error(req.URL)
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
			t.Error(req.URL)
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
