package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"poe2filter/internal/trade"
)

type ImpactRow struct {
	Ratio float64 `json:"ratio"`
	Label string  `json:"label"`
}

type impactCache struct {
	mu      sync.Mutex
	results map[[32]byte][]ImpactRow
}

// AnalyzeModImpact receives the card's baseline followed by one query per
// selected modifier. The card builds both with the ordinary query builder.
func (s *AppService) AnalyzeModImpact(ctx context.Context, run string, queries []trade.EvaluateRequest) ([]ImpactRow, error) {
	host := s.overlayClient.Host()
	league := s.eng.Config().LeagueName
	if league == "" {
		league = s.overlayClient.League()
	}
	for i := range queries {
		if queries[i].League == "" {
			queries[i].League = league
		}
	}
	var divine, chaos float64
	if last := s.eng.State().Last; last != nil {
		divine, chaos = last.DivineEx, last.ChaosEx
	} else if snapshot := s.eng.Prices(); snapshot != nil {
		divine, chaos = snapshot.Rates.DivineEx, snapshot.Rates.ChaosEx
	}
	sample := func(ctx context.Context, q trade.EvaluateRequest) (trade.Evaluation, error) {
		if s.overlayClient.Host() != host {
			return trade.Evaluation{}, errors.New("trade edition changed")
		}
		// The price check normally fetched the baseline just before this call.
		encoded, err := json.Marshal(q)
		if err != nil {
			return trade.Evaluation{}, err
		}
		s.overlayEvalMu.Lock()
		entry, found := s.overlayEvalCache[host+string(encoded)]
		s.overlayEvalMu.Unlock()
		if found && time.Now().Before(entry.expiresAt) {
			return entry.result, nil
		}
		result, err := s.overlayClient.Evaluate(ctx, q)
		if s.overlayClient.Host() != host {
			return trade.Evaluation{}, errors.New("trade edition changed")
		}
		return result, err
	}
	return s.modImpact.analyze(ctx, host, queries, divine, chaos, sample, func(done int) {
		s.overlayWindow.EmitEvent("mod-impact-progress", map[string]any{"run": run, "done": done})
	})
}

func (cache *impactCache) analyze(ctx context.Context, host string, queries []trade.EvaluateRequest, divine, chaos float64,
	evaluate func(context.Context, trade.EvaluateRequest) (trade.Evaluation, error), progress func(int)) ([]ImpactRow, error) {
	if len(queries) < 2 {
		return []ImpactRow{}, nil
	}
	data, err := json.Marshal([]any{host, queries, divine, chaos})
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256(data)
	cache.mu.Lock()
	cached, ok := cache.results[key]
	cache.mu.Unlock()
	if ok {
		return cached, nil
	}

	rows := make([]ImpactRow, len(queries)-1)
	var baseline float64
	for i, q := range queries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := evaluate(ctx, q)
		if err != nil {
			return nil, err
		}
		median := impactMedian(result.Listings, divine, chaos)
		if i == 0 {
			baseline = median
			if baseline == 0 {
				break
			}
		} else if median > 0 {
			rows[i-1] = impactRow(baseline / median)
		}
		progress(i + 1)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.results == nil {
		cache.results = make(map[[32]byte][]ImpactRow)
	}
	cache.results[key] = rows
	return rows, nil
}

// Use the same exalted-orb rates as the compact card's worth estimate.
func impactMedian(listings []trade.EvaluatedListing, divine, chaos float64) float64 {
	var values []float64
	for _, listing := range listings[:min(len(listings), trade.FetchPageSize)] {
		var rate float64
		switch listing.Currency {
		case "exalted":
			rate = 1
		case "divine":
			rate = divine
		case "chaos":
			rate = chaos
		}
		if value := listing.Amount * rate; value > 0 {
			values = append(values, value)
		}
	}
	if len(values) < 5 {
		return 0
	}
	slices.Sort(values)
	return (values[(len(values)-1)/2] + values[len(values)/2]) / 2
}

func impactRow(ratio float64) ImpactRow {
	row := ImpactRow{Ratio: ratio}
	switch {
	case ratio >= 1.35:
		row.Label = "key"
	case ratio >= 1.1:
		row.Label = "notable"
	}
	return row
}
