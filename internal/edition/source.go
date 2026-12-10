package edition

import "sync"

func Resolve(setting, observed string) Edition {
	if setting == "international" || (setting != "kakao" && observed == "international") {
		return international
	}
	return kakao
}

// Source retains the last known game process when a setting changes or the game loses focus.
type Source struct {
	mu       sync.RWMutex
	current  Edition
	observed string
}

func NewSource(setting, observed string) *Source {
	return &Source{current: Resolve(setting, observed), observed: observed}
}
func (s *Source) Current() Edition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}
func (s *Source) Update(setting, observed string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if observed != "" {
		s.observed = observed
	}
	next := Resolve(setting, s.observed)
	changed := next.ID() != s.current.ID()
	s.current = next
	return changed
}
