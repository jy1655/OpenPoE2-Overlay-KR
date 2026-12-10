package guides

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/useragent"
)

const (
	// ListTTL is how long a fetched version list is used before asking the
	// sites again; patch notes come a few times a week at most.
	ListTTL = 3 * time.Hour
	// DocTTL is how long a fetched note is kept; notes gain hotfix lines.
	DocTTL = 6 * time.Hour
	// Bump when a parser change requires fetching the source again.
	docCacheVersion = 1
	// RequestGap spaces the requests: one at a time, never faster than this.
	RequestGap = 1500 * time.Millisecond
	// communityLimit is how many recent posts one list request asks for;
	// the list carries each post's full text (about 0.5–0.8 MB for 1.0.0).
	communityLimit = 6
	maxResponse    = 24 << 20
)

// Fetcher asks the sites one request at a time, with a gap between
// requests, and keeps what it read in a cache folder.
type Fetcher struct {
	Dir    string // cache folder
	Client *http.Client
	Now    func() time.Time
	Gap    time.Duration // between requests

	mu   sync.Mutex // one request at a time
	last time.Time

	indexMu sync.Mutex // one list refresh at a time
}

// NewFetcher caches under dir.
func NewFetcher(dir string) *Fetcher {
	return &Fetcher{Dir: dir, Client: &http.Client{Timeout: 30 * time.Second}, Now: time.Now, Gap: RequestGap}
}

func (f *Fetcher) get(ctx context.Context, rawURL string, accept string) ([]byte, error) {
	return f.getWithClient(ctx, f.Client, rawURL, accept)
}

func (f *Fetcher) getWithClient(ctx context.Context, client *http.Client, rawURL string, accept string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if wait := f.Gap - time.Since(f.last); wait > 0 && !f.last.IsZero() {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	defer func() { f.last = time.Now() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", useragent.Value())
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", hostOf(rawURL), resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponse {
		return nil, fmt.Errorf("%s: response too large", hostOf(rawURL))
	}
	return body, nil
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return raw
}

// --- Cache files --------------------------------------------------------------

type cachedList struct {
	FetchedAt int64         `json:"fetchedAt"`
	Sources   []PatchSource `json:"sources"`
}

type cachedDoc struct {
	Version   int         `json:"version"`
	FetchedAt int64       `json:"fetchedAt"`
	Title     string      `json:"title"`
	Lines     []PatchLine `json:"lines"`
}

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func (f *Fetcher) path(parts ...string) string {
	name := unsafeName.ReplaceAllString(strings.Join(parts, "-"), "_")
	return filepath.Join(f.Dir, name+".json")
}

func (f *Fetcher) readJSON(path string, v any) bool {
	raw, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(raw, v) == nil
}

func (f *Fetcher) writeJSON(path string, v any) error {
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (f *Fetcher) fresh(fetchedAt int64, ttl time.Duration) bool {
	return fetchedAt > 0 && f.Now().Sub(time.UnixMilli(fetchedAt)) < ttl
}

// --- Lists --------------------------------------------------------------------

// listSource is one place versions are listed.
type listSource struct {
	name string // cache name
	lang string // "ko" or "en"
	kind string // "community" or "forum"
	host string
	path string
}

var listSources = []listSource{
	{"community-ko", "ko", "community", CommunityKO, "/internal-api/community/posts?limit=" + fmt.Sprint(communityLimit) + "&offset=0&sort=new&tags%5B%5D=patch-notes"},
	{"community-en", "en", "community", CommunityEN, "/internal-api/community/posts?limit=" + fmt.Sprint(communityLimit) + "&offset=0&sort=new&tags%5B%5D=patch-notes"},
	{"forum-ko", "ko", "forum", ForumKO, forumListKO},
	{"forum-en", "en", "forum", ForumEN, forumListEN},
}

// PatchIndex is the version list the tab shows.
type PatchIndex struct {
	Entries   []PatchEntry `json:"entries"`
	FetchedAt int64        `json:"fetchedAt"` // oldest list in use
	Errors    []string     `json:"errors"`    // sites that could not be read this time
}

// Index returns the version list, asking a site again only when its cached
// list is older than ListTTL (or force). A site that fails keeps its last
// list.
func (f *Fetcher) Index(ctx context.Context, force bool) PatchIndex {
	f.indexMu.Lock()
	defer f.indexMu.Unlock()
	idx := PatchIndex{Errors: []string{}}
	sources := map[string][]PatchSource{}
	for _, ls := range listSources {
		var cached cachedList
		have := f.readJSON(f.path("list", ls.name), &cached)
		if !have || force || !f.fresh(cached.FetchedAt, ListTTL) {
			list, err := f.fetchList(ctx, ls)
			if err != nil {
				idx.Errors = append(idx.Errors, fmt.Sprintf("%s: %v", hostOf(ls.host), err))
			} else {
				cached = cachedList{FetchedAt: f.Now().UnixMilli(), Sources: list}
				have = true
				_ = f.writeJSON(f.path("list", ls.name), cached)
			}
		}
		if !have {
			continue
		}
		if idx.FetchedAt == 0 || cached.FetchedAt < idx.FetchedAt {
			idx.FetchedAt = cached.FetchedAt
		}
		sources[ls.lang] = append(sources[ls.lang], cached.Sources...)
	}
	idx.Entries = MergeEntries(sources)
	return idx
}

func (f *Fetcher) fetchList(ctx context.Context, ls listSource) ([]PatchSource, error) {
	if ls.kind == "community" {
		body, err := f.get(ctx, ls.host+ls.path, "application/json")
		if err != nil {
			return nil, err
		}
		list, docs, err := ParseCommunityList(body, ls.host)
		if err != nil {
			return nil, err
		}
		// The list carries the posts' text: keep it so opening one asks
		// nothing more.
		now := f.Now().UnixMilli()
		for _, src := range list {
			_ = f.writeJSON(f.path("doc", src.Kind, hostOf(src.Host), src.ID), cachedDoc{Version: docCacheVersion, FetchedAt: now, Title: src.Title, Lines: docs[src.ID]})
		}
		return list, nil
	}
	body, err := f.get(ctx, ls.host+ls.path, "text/html")
	if err != nil {
		return nil, err
	}
	list := ParseForumList(body, ls.host)
	if len(list) == 0 {
		return nil, errors.New("no threads found (page layout changed?)")
	}
	return list, nil
}

// Doc reuses fresh lines parsed by the current version. A failed refresh
// falls back to the cached lines, including ones from an older parser.
func (f *Fetcher) Doc(ctx context.Context, src PatchSource, force bool) (cachedDoc, error) {
	path := f.path("doc", src.Kind, hostOf(src.Host), src.ID)
	var cached cachedDoc
	have := f.readJSON(path, &cached)
	if have && cached.Version == docCacheVersion && !force && f.fresh(cached.FetchedAt, DocTTL) {
		return cached, nil
	}
	var lines []PatchLine
	var err error
	if src.Kind == "community" {
		var body []byte
		if body, err = f.get(ctx, src.Host+"/internal-api/community/posts/"+url.PathEscape(src.ID), "application/json"); err == nil {
			_, lines, err = ParseCommunityPost(body, src.Host)
		}
	} else {
		var body []byte
		if body, err = f.get(ctx, src.Host+"/forum/view-thread/"+url.PathEscape(src.ID), "text/html"); err == nil {
			lines = ForumThreadLines(body)
			if len(lines) == 0 {
				err = errors.New("no post text found (page layout changed?)")
			}
		}
	}
	if err != nil {
		if have {
			return cached, nil
		}
		return cachedDoc{}, err
	}
	cached = cachedDoc{Version: docCacheVersion, FetchedAt: f.Now().UnixMilli(), Title: src.Title, Lines: lines}
	_ = f.writeJSON(path, cached)
	return cached, nil
}
