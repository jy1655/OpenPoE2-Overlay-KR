package campaign

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"poe2filter/internal/prices"
)

// Personal campaign progress: per character, which of the campaign's
// lasting rewards are done and a memo per area, kept on this PC only
// (data\campaign_progress.json), as POE2WAY's act guide keeps them in the
// browser's storage. A reward is a note of kind "must" in an area that is
// not a town: a town's notes list again the act's rewards found elsewhere.

// Limits of what is kept.
const (
	MaxCharacters = 50
	MaxNameLen    = 40
	MaxMemoLen    = 1000
)

// ErrBadName is returned for an empty or too long character name.
var ErrBadName = errors.New("campaign: bad character name")

// Reward is one checklist entry: a "must" note, by its key.
type Reward struct {
	Key  string `json:"key"`
	Area string `json:"area"`
	Act  string `json:"act"`
	Note int    `json:"note"` // index in the area's notes
}

// NoteKey is a note's key in the progress file: the area and a hash of the
// note's English text, so a note keeps its mark while notes are added or
// moved around it, and loses it only when its own text changes.
func NoteKey(areaID string, n Note) string {
	sum := sha1.Sum([]byte(n.EN))
	return areaID + "#" + hex.EncodeToString(sum[:4])
}

// Rewards lists the guide's checklist, in campaign order.
func Rewards(g *Guide) []Reward {
	var out []Reward
	for _, act := range g.Acts {
		for _, a := range act.Areas {
			if strings.Contains(a.ID, "_town") {
				continue
			}
			for i, n := range a.Notes {
				if n.Kind == KindMust {
					out = append(out, Reward{Key: NoteKey(a.ID, n), Area: a.ID, Act: act.ID, Note: i})
				}
			}
		}
	}
	return out
}

// Character is one character's progress. Done maps reward keys to when
// they were marked (Unix ms); Memos maps area ids to the player's memo.
type Character struct {
	Name    string            `json:"name"`
	Manual  bool              `json:"manual,omitempty"`
	Done    map[string]int64  `json:"done"`
	Memos   map[string]string `json:"memos"`
	Updated int64             `json:"updated"`
}

// Progress is the whole progress file. Selected is the character picked by
// hand ("" follows the character the game's log names).
type Progress struct {
	Characters []*Character `json:"characters"`
	Selected   string       `json:"selected,omitempty"`
}

// ProgressStore keeps the progress file.
type ProgressStore struct {
	path string
	mu   sync.Mutex
	p    *Progress
}

// NewProgressStore keeps its file at dataDir\data\campaign_progress.json.
func NewProgressStore(dataDir string) *ProgressStore {
	return &ProgressStore{path: filepath.Join(dataDir, "data", "campaign_progress.json")}
}

func (s *ProgressStore) loadLocked() *Progress {
	if s.p == nil {
		p := &Progress{}
		if raw, err := os.ReadFile(s.path); err == nil {
			_ = json.Unmarshal(raw, p)
		}
		p.Characters = slices.DeleteFunc(p.Characters, func(c *Character) bool { return c == nil || c.Name == "" })
		for _, c := range p.Characters {
			if c.Done == nil {
				c.Done = map[string]int64{}
			}
			if c.Memos == nil {
				c.Memos = map[string]string{}
			}
		}
		s.p = p
	}
	return s.p
}

// Snapshot returns a copy of the progress.
func (s *ProgressStore) Snapshot() Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadLocked()
	out := Progress{Selected: p.Selected}
	for _, c := range p.Characters {
		cp := *c
		cp.Done = cloneMap(c.Done)
		cp.Memos = cloneMap(c.Memos)
		out.Characters = append(out.Characters, &cp)
	}
	return out
}

func cloneMap[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// CleanName trims a character name and checks its length.
func CleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxNameLen {
		return "", ErrBadName
	}
	return name, nil
}

// find returns the character named name (case kept as first seen).
func (p *Progress) find(name string) *Character {
	for _, c := range p.Characters {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// ensure returns the character named name, adding it when missing; the
// least recently changed character goes when there are too many.
func (p *Progress) ensure(name string, manual bool) *Character {
	if c := p.find(name); c != nil {
		return c
	}
	if len(p.Characters) >= MaxCharacters {
		oldest := 0
		for i, c := range p.Characters {
			if c.Updated < p.Characters[oldest].Updated {
				oldest = i
			}
		}
		p.Characters = slices.Delete(p.Characters, oldest, oldest+1)
	}
	c := &Character{Name: name, Manual: manual, Done: map[string]int64{}, Memos: map[string]string{}}
	p.Characters = append(p.Characters, c)
	return c
}

func (s *ProgressStore) change(f func(p *Progress) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.loadLocked()
	if err := f(p); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return prices.WriteFileAtomic(s.path, raw)
}

// AddCharacter adds a character by hand (a profile for a character the
// log has not named, or for playing without the log) and selects it.
func (s *ProgressStore) AddCharacter(name string) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", err
	}
	return name, s.change(func(p *Progress) error {
		c := p.ensure(name, true)
		c.Updated = time.Now().UnixMilli()
		p.Selected = name
		return nil
	})
}

// RemoveCharacter forgets a character's progress.
func (s *ProgressStore) RemoveCharacter(name string) error {
	return s.change(func(p *Progress) error {
		p.Characters = slices.DeleteFunc(p.Characters, func(c *Character) bool { return c.Name == name })
		if p.Selected == name {
			p.Selected = ""
		}
		return nil
	})
}

// Select picks the character shown ("" follows the game's log).
func (s *ProgressStore) Select(name string) error {
	return s.change(func(p *Progress) error {
		if name != "" && p.find(name) == nil {
			return ErrBadName
		}
		p.Selected = name
		return nil
	})
}

// SetDone marks a reward done or not for a character; a character the
// log named is added on its first mark.
func (s *ProgressStore) SetDone(name, key string, done bool, valid func(string) bool) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	if !valid(key) {
		return errors.New("campaign: unknown reward")
	}
	return s.change(func(p *Progress) error {
		c := p.ensure(name, false)
		now := time.Now().UnixMilli()
		if done {
			c.Done[key] = now
		} else {
			delete(c.Done, key)
		}
		c.Updated = now
		return nil
	})
}

// SetMemo keeps a character's memo for an area; an empty memo is removed.
func (s *ProgressStore) SetMemo(name, area, memo string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	if _, _, ok := Find(area); !ok {
		return errors.New("campaign: unknown area")
	}
	memo = strings.TrimSpace(strings.ReplaceAll(memo, "\r\n", "\n"))
	if utf8.RuneCountInString(memo) > MaxMemoLen {
		memo = string([]rune(memo)[:MaxMemoLen])
	}
	return s.change(func(p *Progress) error {
		c := p.ensure(name, false)
		if memo == "" {
			delete(c.Memos, area)
		} else {
			c.Memos[area] = memo
		}
		c.Updated = time.Now().UnixMilli()
		return nil
	})
}

// Count tells how many of rewards the character has done.
func (c *Character) Count(rewards []Reward) int {
	n := 0
	if c == nil {
		return 0
	}
	for _, r := range rewards {
		if _, ok := c.Done[r.Key]; ok {
			n++
		}
	}
	return n
}

// Get returns the character named name, nil when there is none.
func (p *Progress) Get(name string) *Character { return p.find(name) }

// Touch adds a character the game's log named, with no progress yet.
func (s *ProgressStore) Touch(name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	return s.change(func(p *Progress) error {
		p.ensure(name, false).Updated = time.Now().UnixMilli()
		return nil
	})
}
