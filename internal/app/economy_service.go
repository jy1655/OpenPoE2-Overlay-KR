package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"poe2filter/internal/collector"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

type EconomyResult[T any] struct {
	Data    T         `json:"data"`
	Updated time.Time `json:"updated"`
	Attempt time.Time `json:"attempt"`
}

func (s *AppService) EconomyCatalog(league string) (EconomyResult[[]collector.EconomyItem], error) {
	return cachedEconomy(s, league, "catalog", func(now time.Time) ([]collector.EconomyItem, error) {
		items, err := collector.EconomyItems(context.Background(), collector.NewHTTPClient(), league)
		if err != nil {
			return nil, err
		}
		if ko := overlay.LocaleByLang("ko"); ko != nil {
			names := make([]string, len(items))
			for i, item := range items {
				names[i] = item.Name
			}
			local := map[string]string{}
			for _, name := range ko.NamesFor(names) {
				if en, ok := ko.EnglishName(name); ok {
					local[en] = name
				}
			}
			for i := range items {
				items[i].Korean = local[items[i].Name]
			}
		}
		return items, nil
	})
}

func (s *AppService) EconomyHistory(league string, id int, unit string) (EconomyResult[collector.EconomySeries], error) {
	if id <= 0 || (unit != "chaos" && unit != "exalted" && unit != "divine") {
		return EconomyResult[collector.EconomySeries]{}, errors.New("invalid economy item or currency")
	}
	return cachedEconomy(s, league, fmt.Sprintf("%d-%s", id, unit), func(now time.Time) (collector.EconomySeries, error) {
		return collector.EconomyHistory(context.Background(), collector.NewHTTPClient(), league, id, unit, now)
	})
}

func cachedEconomy[T any](s *AppService, league, key string, fetch func(time.Time) (T, error)) (EconomyResult[T], error) {
	s.economyMu.Lock()
	defer s.economyMu.Unlock()
	path := filepath.Join(s.meta.DataDir, "economy-v1", fmt.Sprintf("%x", sha256.Sum256([]byte(league))), key+".json")
	var entry EconomyResult[T]
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &entry) != nil {
			entry = EconomyResult[T]{}
		}
	}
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
