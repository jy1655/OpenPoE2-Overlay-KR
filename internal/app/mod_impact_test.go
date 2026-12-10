package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/trade"
)

func pricedRows(n int, amount float64, currency string) trade.Evaluation {
	listings := make([]trade.EvaluatedListing, n)
	for i := range listings {
		listings[i] = trade.EvaluatedListing{Amount: amount, Currency: currency}
	}
	return trade.Evaluation{Listings: listings}
}

func TestModImpact(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		with, without           float64
		withCount, withoutCount int
		want                    ImpactRow
	}{
		{"key boundary", 135, 100, 5, 5, ImpactRow{1.35, "key"}},
		{"notable boundary", 110, 100, 5, 5, ImpactRow{1.1, "notable"}},
		{"below notable", 109, 100, 5, 5, ImpactRow{1.09, ""}},
		{"sparse baseline", 135, 100, 4, 5, ImpactRow{}},
		{"sparse comparison", 135, 100, 5, 4, ImpactRow{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cache impactCache
			queries := []trade.EvaluateRequest{{Stats: []trade.SelectedStat{{ID: "life"}}}, {}}
			var calls int
			sample := func(ctx context.Context, q trade.EvaluateRequest) (trade.Evaluation, error) {
				calls++
				if len(q.Stats) > 0 {
					return pricedRows(tc.withCount, tc.with/10, "divine"), nil
				}
				return pricedRows(tc.withoutCount, tc.without, "exalted"), nil
			}
			wantCalls := 2
			if tc.withCount < 5 {
				wantCalls = 1
			}
			for _, host := range []string{edition.Kakao().Host(), edition.International().Host()} {
				before := calls
				for range 2 {
					rows, err := cache.analyze(context.Background(), host, queries, 10, 1, sample, func(int) {})
					if err != nil || !slices.Equal(rows, []ImpactRow{tc.want}) {
						t.Fatalf("rows %v, error %v", rows, err)
					}
				}
				if calls-before != wantCalls {
					t.Fatalf("made %d calls, want %d", calls-before, wantCalls)
				}
			}
		})
	}
}

func TestImpactMedian(t *testing.T) {
	listings := []trade.EvaluatedListing{
		{Currency: "divine", Amount: 4}, {Currency: "chaos", Amount: 2}, {Currency: "exalted", Amount: 7},
		{Currency: "exalted", Amount: 11}, {Currency: "exalted", Amount: 13}, {Currency: "exalted", Amount: 5},
		{Currency: "unknown", Amount: 100}, {}, {}, {}, {Currency: "exalted", Amount: 100},
	}
	// Converted first page: 4, 5, 7, 11, 13, 40.
	if got := impactMedian(listings, 10, 2); got != 9 {
		t.Fatalf("median %v, want 9", got)
	}
	if got := impactMedian(listings, 0, 0); got != 0 {
		t.Fatalf("four convertible listings produced %v", got)
	}
}

func TestImpactCancelAndRetry(t *testing.T) {
	var cache impactCache
	queries := make([]trade.EvaluateRequest, 3)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	sample := func(received context.Context, _ trade.EvaluateRequest) (trade.Evaluation, error) {
		calls++
		if calls == 2 {
			cancel()
			return trade.Evaluation{}, received.Err()
		}
		return pricedRows(5, 10, "exalted"), nil
	}
	rows, err := cache.analyze(ctx, "host", queries, 0, 0, sample, func(int) {})
	if !errors.Is(err, context.Canceled) || rows != nil || calls != 2 {
		t.Fatalf("cancel: %v, %v, calls %d", rows, err, calls)
	}
	var steps []int
	rows, err = cache.analyze(context.Background(), "host", queries, 0, 0, sample, func(done int) { steps = append(steps, done) })
	if err != nil || len(rows) != 2 || calls != 5 || !slices.Equal(steps, []int{1, 2, 3}) {
		t.Fatalf("retry: %v, %v, calls %d, progress %v", rows, err, calls, steps)
	}
}
