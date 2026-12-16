package app

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"

	"poe2filter/internal/i18n"
	"poe2filter/internal/overlay"
)

type settingsAccess interface {
	Get() overlay.Settings
	Update(func(*overlay.Settings)) (overlay.Settings, error)
	Subscribe(func(overlay.Settings, overlay.Settings))
}

type settingsStore struct {
	writes sync.Mutex
	mu     sync.RWMutex
	value  overlay.Settings
	path   string
	// lock also serializes hotkey capture and initial shortcut registration.
	lock        sync.Locker
	rebind      func(overlay.Settings, overlay.Settings) error
	subscribers []func(overlay.Settings, overlay.Settings)
	pending     []func()
	delivering  bool
}

func copySettings(v overlay.Settings) overlay.Settings {
	v.CustomLinks = slices.Clone(v.CustomLinks)
	v.Commands = slices.Clone(v.Commands)
	v.SheetIDs = slices.Clone(v.SheetIDs)
	v.LootBoxFields = slices.Clone(v.LootBoxFields)
	v.PriceStart = maps.Clone(v.PriceStart)
	v.TradeWhispers.TabSides = maps.Clone(v.TradeWhispers.TabSides)
	v.TradeWhispers.IncomingPrefixes = slices.Clone(v.TradeWhispers.IncomingPrefixes)
	v.TradeWhispers.OutgoingPrefixes = slices.Clone(v.TradeWhispers.OutgoingPrefixes)
	return v
}

func (s *settingsStore) Get() overlay.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return copySettings(s.value)
}

func (s *settingsStore) Subscribe(f func(overlay.Settings, overlay.Settings)) {
	s.writes.Lock()
	defer s.writes.Unlock()
	s.subscribers = append(s.subscribers, f)
}

func (s *settingsStore) Update(f func(*overlay.Settings)) (overlay.Settings, error) {
	return s.update(func(next *overlay.Settings) error { f(next); return nil })
}

// Deliver changes in commit order outside the write lock. A window callback can
// write another setting while a subscriber is waiting for the UI thread.
func (s *settingsStore) update(f func(*overlay.Settings) error) (overlay.Settings, error) {
	s.writes.Lock()
	next, err := s.apply(f)
	if err != nil || s.delivering {
		s.writes.Unlock()
		return next, err
	}
	s.delivering = true
	for len(s.pending) > 0 {
		notify := s.pending[0]
		s.pending[0] = nil
		s.pending = s.pending[1:]
		s.writes.Unlock()
		notify()
		s.writes.Lock()
	}
	s.delivering = false
	s.writes.Unlock()
	return next, nil
}

func (s *settingsStore) apply(f func(*overlay.Settings) error) (overlay.Settings, error) {
	old := s.Get()
	next := copySettings(old)
	if err := f(&next); err != nil {
		return old, err
	}
	if !slices.Equal(old.CustomLinks, next.CustomLinks) && !overlay.ValidCustomLinks(next.CustomLinks) {
		return old, errors.New(i18n.T("links.invalid"))
	}
	next.Normalize()
	if reflect.DeepEqual(old, next) {
		return old, nil
	}
	if err := next.DistinctHotkeys(); (next.Enabled || next.ChatEnabled) && err != nil {
		return old, err
	}
	if err := s.commit(old, next); err != nil {
		return old, err
	}
	subscribers := s.subscribers
	s.pending = append(s.pending, func() {
		for _, notify := range subscribers {
			notify(copySettings(old), copySettings(next))
		}
	})
	return copySettings(next), nil
}

func (s *settingsStore) commit(old, next overlay.Settings) error {
	if s.lock != nil {
		s.lock.Lock()
		defer s.lock.Unlock()
	}
	if s.rebind != nil {
		if err := s.rebind(old, next); err != nil {
			return err
		}
	}
	if err := overlay.SaveSettings(s.path, next); err != nil {
		if s.rebind != nil {
			_ = s.rebind(next, old)
		}
		return err
	}
	s.mu.Lock()
	s.value = copySettings(next)
	s.mu.Unlock()
	return nil
}

func (s *settingsStore) patch(changes map[string]any) (overlay.Settings, error) {
	data, err := json.Marshal(changes)
	if err != nil {
		return s.Get(), err
	}
	return s.update(func(next *overlay.Settings) error { return json.Unmarshal(data, next) })
}
