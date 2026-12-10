package trade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/edition"
)

type stashTestAPI struct {
	t                 *testing.T
	searches, fetches int
	missing           bool
	allPrices         bool
}

func (a *stashTestAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != edition.Kakao().Host() || req.Header.Get("Cookie") != "" {
		a.t.Fatal("public reader sent wrong host or credentials")
	}
	var result any
	if req.Method == "POST" {
		var body struct {
			Query struct {
				Status  Option
				Type    string
				Filters map[string]struct {
					Filters map[string]struct {
						Input, Option string
						Min, Max      float64
					}
				}
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			a.t.Fatal(err)
		}
		q := body.Query
		f := q.Filters["trade_filters"].Filters
		p, withPrice := f["price"]
		if withPrice == a.allPrices || withPrice && (p.Option != "alch" || p.Min != 99 || p.Max != 99) {
			a.t.Fatal(q)
		}
		if q.Status.Option != "any" || f["account"].Input != "Player#42" || f["sale_type"].Option != "any" {
			a.t.Fatal(q)
		}
		if q.Type != "" && q.Filters["type_filters"].Filters["category"].Option != "accessory" {
			a.t.Fatal("type partition lost category", q)
		}
		a.searches++
		var ids []string
		for i := 0; i < 121; i++ {
			if q.Type == "Ruby Ring" && i%2 != 0 || q.Type == "Gold Ring" && i%2 == 0 {
				continue
			}
			ids = append(ids, fmt.Sprintf("%016x", i))
		}
		result = SearchResult{ID: "q", Total: len(ids), Result: ids[:min(100, len(ids))]}
	} else {
		a.fetches++
		ids := strings.Split(strings.TrimPrefix(req.URL.Path, "/api/trade2/fetch/"), ",")
		if len(ids) > 10 {
			a.t.Fatal("fetch exceeded limit")
		}
		var rows []any
		for _, id := range ids {
			if a.missing {
				continue
			}
			n, _ := strconv.ParseInt(id, 16, 64)
			base := "Ruby Ring"
			if n%2 == 1 {
				base = "Gold Ring"
			}
			listing := map[string]any{"account": map[string]string{"name": "Player#42"}, "stash": map[string]any{"name": "A", "x": 0, "y": 3}}
			if !a.allPrices {
				listing["price"] = map[string]any{"amount": 99, "currency": "alch"}
			} else if n%2 == 1 {
				listing["price"] = map[string]any{"amount": 2, "currency": "divine"}
			}
			rows = append(rows, map[string]any{"id": id, "listing": listing, "item": map[string]any{"baseType": base, "stackSize": 7, "w": 2, "h": 3}})
		}
		result = map[string]any{"result": rows}
	}
	raw, _ := json.Marshal(result)
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw))), Request: req}, nil
}

func TestStashSplitAndFetch(t *testing.T) {
	api := &stashTestAPI{t: t}
	c := NewInteractiveClient(edition.Kakao(), "League", 1)
	c.SetKakaoSession("test")
	c.http.Transport = api
	c.Fetch = NewLimiter(1, []Rule{{Hits: 10000, Period: time.Second}})
	c.Fetch.SetEvenPacing(false)
	c.Search = NewLimiter(1, []Rule{{Hits: 10000, Period: time.Second}})
	c.Search.SetEvenPacing(false)
	reader := c.PublicReader()
	parts := func() (StashPartitions, error) { return StashPartitions{Categories: []string{"accessory"}}, nil }
	rows, err := reader.CollectStash(t.Context(), "Player#42", "alch", 99, parts, func(int, int) {})
	if err != nil || len(rows) != 121 || api.searches != 4 || api.fetches < 13 {
		t.Fatalf("rows %d, searches %d, fetches %d, %v", len(rows), api.searches, api.fetches, err)
	}
	r := rows[0]
	if r.Stack != 7 || r.W != 2 || r.H != 3 || r.Stash.X == nil || *r.Stash.X != 0 || *r.Stash.Y != 3 {
		t.Fatal(r)
	}
	api.allPrices = true
	rows, err = reader.CollectStash(t.Context(), "Player#42", "", 0, parts, func(int, int) {})
	if err != nil || len(rows) != 121 || rows[0].Currency != "" || rows[1].Currency != "divine" || rows[0].Stack != 7 {
		t.Fatalf("mixed listings: %d, %v", len(rows), err)
	}
	api.allPrices = false
	api.missing = true
	if _, err := reader.CollectStash(t.Context(), "Player#42", "alch", 99, parts, func(int, int) {}); err == nil {
		t.Fatal("incomplete fetch accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Block in the shared limiter, before any HTTP call.
	reader.Search = NewLimiter(1, []Rule{{Hits: 1, Period: time.Hour}})
	_ = reader.Search.Wait(t.Context())
	if _, err := reader.CollectStash(ctx, "Player#42", "alch", 99, parts, func(int, int) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
