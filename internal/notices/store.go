package notices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"poe2filter/internal/prices"
	"poe2filter/internal/useragent"
)

// How often the notices are fetched at most, and how long to wait after a
// failed fetch before trying again.
const (
	RefreshEvery = 4 * time.Hour
	RetryAfter   = 30 * time.Minute
	fetchTimeout = 15 * time.Second
	// maxRead and maxOpened bound the kept ids: old ones go first.
	maxRead   = 200
	maxOpened = 100
)

// cacheFile is data/notices_cache.json: the last notices file fetched.
type cacheFile struct {
	FetchedAt time.Time       `json:"fetchedAt"`
	TriedAt   time.Time       `json:"triedAt"`
	ETag      string          `json:"etag,omitempty"`
	Raw       json.RawMessage `json:"raw,omitempty"`
}

// State is data/home_state.json: the notices read and the features opened,
// oldest first.
type State struct {
	Read   []string `json:"read"`
	Opened []string `json:"opened"`
}

// Store keeps the cached notices file and what the player read and opened.
type Store struct {
	cachePath string
	statePath string
	// URL is fetched by Refresh; Client is its HTTP client.
	URL    string
	Client *http.Client

	mu        sync.Mutex
	cache     *cacheFile
	state     *State
	inFlight  bool
	lastError string
}

// NewStore keeps its files under dataDir\data.
func NewStore(dataDir string) *Store {
	return &Store{
		cachePath: filepath.Join(dataDir, "data", "notices_cache.json"),
		statePath: filepath.Join(dataDir, "data", "home_state.json"),
		URL:       SourceURL,
		Client:    &http.Client{Timeout: fetchTimeout},
	}
}

func (s *Store) loadLocked() {
	if s.cache == nil {
		c := &cacheFile{}
		if raw, err := os.ReadFile(s.cachePath); err == nil {
			_ = json.Unmarshal(raw, c)
		}
		s.cache = c
	}
	if s.state == nil {
		st := &State{}
		if raw, err := os.ReadFile(s.statePath); err == nil {
			_ = json.Unmarshal(raw, st)
		}
		s.state = st
	}
}

// Notices returns the cached notices to show now, with their read marks.
func (s *Store) Notices(now time.Time, version string) []View {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	out := []View{}
	if len(s.cache.Raw) == 0 {
		return out
	}
	list, err := Parse(s.cache.Raw, now, version)
	if err != nil {
		return out
	}
	for _, n := range list {
		out = append(out, View{
			ID: n.ID, Title: n.Title, Blocks: Blocks(n.Body), Pinned: n.Pinned,
			Since: n.Since, Link: n.Link, Read: slices.Contains(s.state.Read, n.ID),
		})
	}
	return out
}

// LastError is the last fetch's failure ("" after a success).
func (s *Store) LastError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastError
}

// Refresh fetches the notices file when due (or always with force) and
// tells whether the cached file changed. A failure keeps the old file.
func (s *Store) Refresh(ctx context.Context, now time.Time, force bool) (bool, error) {
	s.mu.Lock()
	s.loadLocked()
	due := now.Sub(s.cache.FetchedAt) >= RefreshEvery && now.Sub(s.cache.TriedAt) >= RetryAfter
	if s.inFlight || (!force && !due) {
		s.mu.Unlock()
		return false, nil
	}
	s.inFlight = true
	etag := s.cache.ETag
	s.mu.Unlock()

	raw, newTag, notModified, err := s.fetch(ctx, etag)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight = false
	s.cache.TriedAt = now
	changed := false
	switch {
	case err != nil:
		s.lastError = err.Error()
	case notModified:
		s.cache.FetchedAt, s.lastError = now, ""
	default:
		// Only a file that reads as notices replaces the cache.
		if _, perr := Parse(raw, now, ""); perr != nil {
			err = fmt.Errorf("notices: %w", perr)
			s.lastError = err.Error()
			break
		}
		changed = string(raw) != string(s.cache.Raw)
		s.cache.Raw, s.cache.ETag, s.cache.FetchedAt, s.lastError = raw, newTag, now, ""
	}
	if data, merr := json.Marshal(s.cache); merr == nil {
		if werr := prices.WriteFileAtomic(s.cachePath, data); werr != nil && err == nil {
			err = werr
		}
	}
	return changed, err
}

func (s *Store) fetch(ctx context.Context, etag string) (raw []byte, newTag string, notModified bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, "", false, err
	}
	req.Header.Set("User-Agent", useragent.Value())
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("notices: HTTP %d", resp.StatusCode)
	}
	raw, err = io.ReadAll(io.LimitReader(resp.Body, MaxFileSize+1))
	if err != nil {
		return nil, "", false, err
	}
	if len(raw) > MaxFileSize {
		return nil, "", false, ErrTooLarge
	}
	return raw, resp.Header.Get("ETag"), false, nil
}

// MarkRead marks notices read.
func (s *Store) MarkRead(ids ...string) error {
	return s.update(func(st *State) bool {
		changed := false
		for _, id := range ids {
			if id != "" && len(id) <= maxIDLen && !slices.Contains(st.Read, id) {
				st.Read = append(st.Read, id)
				changed = true
			}
		}
		if over := len(st.Read) - maxRead; over > 0 {
			st.Read = st.Read[over:]
		}
		return changed
	})
}

// MarkOpened marks a feature opened: its "new" dot goes.
func (s *Store) MarkOpened(id string) error {
	if _, ok := FeatureByID(id); !ok {
		return errors.New("notices: unknown feature")
	}
	return s.update(func(st *State) bool {
		if slices.Contains(st.Opened, id) {
			return false
		}
		st.Opened = append(st.Opened, id)
		if over := len(st.Opened) - maxOpened; over > 0 {
			st.Opened = st.Opened[over:]
		}
		return true
	})
}

// Opened returns the ids of the features opened.
func (s *Store) Opened() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	return slices.Clone(s.state.Opened)
}

func (s *Store) update(f func(*State) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if !f(s.state) {
		return nil
	}
	data, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	return prices.WriteFileAtomic(s.statePath, data)
}
