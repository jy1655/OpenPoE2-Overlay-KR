package guides

import (
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// A note an older version saved without pictures opens offline with its
// text; online it gains the pictures once, and they stay when it is opened
// offline again later, after a restart and past the cache's time.
func TestLegacyDocKeepsItsPicturesOfflineAfterTheRefresh(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	srv := fixtureSites(t, &hits, &fail)
	defer srv.Close()
	dir := t.TempDir()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	open := func() *Fetcher {
		f := NewFetcher(dir)
		f.Gap = 0
		f.Now = func() time.Time { return now }
		f.Client = &http.Client{Transport: hostRewrite{srv.URL}}
		return f
	}
	f := open()
	thread := PatchSource{Kind: "forum", Host: ForumKO, ID: "4000849", Title: "0.5.5 패치 노트"}
	legacy := map[string]any{"fetchedAt": now.UnixMilli(), "title": thread.Title, "lines": []PatchLine{{Kind: "text", Text: "Offline copy"}}}
	if err := f.writeJSON(f.path("doc", thread.Kind, hostOf(thread.Host), thread.ID), legacy); err != nil {
		t.Fatal(err)
	}
	hasImage := func(d cachedDoc) bool {
		return slices.ContainsFunc(d.Lines, func(l PatchLine) bool { return l.Kind == "image" && l.ImageURL != "" })
	}

	fail.Store(true)
	doc, err := f.Doc(t.Context(), thread, false)
	if err != nil || len(doc.Lines) != 1 || doc.Lines[0].Text != "Offline copy" {
		t.Fatalf("offline, before the refresh: %v %v", doc.Lines, err)
	}
	fail.Store(false)
	if doc, err = f.Doc(t.Context(), thread, false); err != nil || !hasImage(doc) {
		t.Fatalf("online: no picture, %v", err)
	}
	lines := len(doc.Lines)

	fail.Store(true)
	now = now.Add(DocTTL + time.Hour)
	before := hits.Load()
	doc, err = open().Doc(t.Context(), thread, false)
	if err != nil || !hasImage(doc) || len(doc.Lines) != lines {
		t.Fatalf("offline again: %d lines (had %d), picture %v, %v", len(doc.Lines), lines, hasImage(doc), err)
	}
	if hits.Load() == before {
		t.Fatal("the stale note was not even asked for")
	}
}
