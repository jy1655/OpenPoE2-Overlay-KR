package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"poe2filter/internal/collector"
	"poe2filter/internal/filter"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

type EconomyService struct {
	dataDir     string
	prices      func() *prices.Snapshot
	economyMu   sync.Mutex
	economyNext time.Time
	presetMu    sync.Mutex
}

func newEconomyService(dir string, snapshot func() *prices.Snapshot) *EconomyService {
	return &EconomyService{dataDir: dir, prices: snapshot}
}

type EconomyResult[T any] struct {
	Data    T         `json:"data"`
	Updated time.Time `json:"updated"`
	Attempt time.Time `json:"attempt"`
}

func (s *EconomyService) EconomyCatalog(league string) (EconomyResult[[]collector.EconomyItem], error) {
	result, err := cachedEconomy(s, league, "catalog", func(now time.Time) ([]collector.EconomyItem, error) {
		return collector.EconomyItems(context.Background(), collector.NewHTTPClient(), league)
	})
	for i := range result.Data {
		item := &result.Data[i]
		item.Name, item.Korean = shownNames(item.Name)
	}
	return result, err
}

// shownNames are an item's name now and the Korean client's, "" where the
// Korean locale has none. The source and what is kept of it may still use a
// name from before a patch, so they are looked up for every answer.
func shownNames(name string) (english, korean string) {
	english = filter.BuiltInGameNames().CurrentName(name)
	if ko := overlay.LocaleByLang("ko").ItemDisplayName(english); ko != english {
		korean = ko
	}
	return english, korean
}

func (s *EconomyService) EconomyHistory(league string, id int, unit string) (EconomyResult[collector.EconomySeries], error) {
	if id <= 0 || (unit != "chaos" && unit != "exalted" && unit != "divine") {
		return EconomyResult[collector.EconomySeries]{}, errors.New("invalid economy item or currency")
	}
	return cachedEconomy(s, league, fmt.Sprintf("%d-%s", id, unit), func(now time.Time) (collector.EconomySeries, error) {
		return collector.EconomyHistory(context.Background(), collector.NewHTTPClient(), league, id, unit, now)
	})
}

func economyPath(s *EconomyService, league, key string) string {
	return filepath.Join(s.dataDir, "economy-v1", fmt.Sprintf("%x", sha256.Sum256([]byte(league))), key+".json")
}

// storedEconomy reads a cache entry without refreshing it.
func storedEconomy[T any](path string) (EconomyResult[T], bool) {
	var entry EconomyResult[T]
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &entry) != nil {
		return EconomyResult[T]{}, false
	}
	return entry, true
}

func cachedEconomy[T any](s *EconomyService, league, key string, fetch func(time.Time) (T, error)) (EconomyResult[T], error) {
	s.economyMu.Lock()
	defer s.economyMu.Unlock()
	path := economyPath(s, league, key)
	entry, _ := storedEconomy[T](path)
	now := time.Now().UTC()
	if age := now.Sub(entry.Attempt); age >= 0 && age < time.Hour {
		if entry.Updated.IsZero() {
			return entry, errors.New("economy source unavailable")
		}
		return entry, nil
	}
	// A page loads histories on demand. Leave headroom below Scout's IP quota.
	if delay := time.Until(s.economyNext); delay > 0 {
		time.Sleep(delay)
	}
	now = time.Now().UTC()
	s.economyNext = now.Add(1200 * time.Millisecond)
	data, fetchErr := fetch(now)
	entry.Attempt = now
	if fetchErr == nil {
		entry.Data = data
		entry.Updated = now
	}
	b, err := json.Marshal(entry)
	if err == nil {
		err = prices.WriteFileAtomic(path, b)
	}
	if err != nil {
		return entry, err
	}
	if entry.Updated.IsZero() {
		return entry, fetchErr
	}
	return entry, nil
}
