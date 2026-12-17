package trade

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// PublicReader pins the edition and league for a whole collection. It
// shares the application's HTTP transport and quota, but has no session.
func (c *Client) PublicReader() *Client {
	return &Client{Observe: c.Observe, KakaoSearchName: c.KakaoSearchName, CurrentName: c.CurrentName, retryPublicReads: true, http: c.http, league: c.League(), editions: c.Edition(), Search: c.Search, Fetch: c.Fetch}
}

type StashPosition struct {
	Name string
	X, Y *int
}
type StashPartitions struct{ Categories, Types []string }

// CollectStash keeps the IDs from each parent page, then narrows only
// overflowing searches. Parent totals are checked against distinct IDs:
// stale listings and unsplittable searches cannot produce partial history.
func (c *Client) CollectStash(ctx context.Context, account, currency string, amount float64, partitions func() (StashPartitions, error), progress func(int, int)) ([]EvaluatedListing, error) {
	request := EvaluateRequest{Status: "any", Filters: []SelectedFilter{
		{Group: "trade_filters", ID: "account", Input: account},
		{Group: "trade_filters", ID: "sale_type", Option: "any"},
	}}
	if currency != "" {
		request.Filters = append(request.Filters, SelectedFilter{Group: "trade_filters", ID: "price", Option: currency, Min: &amount, Max: &amount})
	}
	rows := map[string]EvaluatedListing{}
	total := -1
	var plan StashPartitions
	var walk func(EvaluateRequest, int, int, int) (map[string]bool, error)
	walk = func(q EvaluateRequest, depth, lo, hi int) (map[string]bool, error) {
		res, _, err := c.search(ctx, q)
		if err != nil {
			return nil, err
		}
		if total < 0 {
			total = res.Total
		}
		progress(len(rows), total)
		found := map[string]bool{}
		readPage := func(pageResult evaluateSearchResponse) error {
			var pending []string
			for _, id := range pageResult.Result {
				if !found[id] {
					if _, have := rows[id]; !have {
						pending = append(pending, id)
					}
				}
				found[id] = true
			}
			for page := range slices.Chunk(pending, FetchPageSize) {
				batch, err := c.fetchEvaluatedPage(ctx, "", pageResult.ID, page, currency == "", "")
				if err != nil {
					return err
				}
				for _, r := range batch {
					if !slices.Contains(page, r.ID) || !strings.EqualFold(r.Account, account) || (currency != "" && (r.Currency != currency || r.Amount != amount)) || r.Stash.Name == "" {
						return fmt.Errorf("listing changed or stash name unavailable; retry collection")
					}
					rows[r.ID] = r
				}
				for _, id := range page {
					if _, ok := rows[id]; !ok {
						return fmt.Errorf("listing disappeared; retry collection")
					}
				}
				progress(len(rows), total)
			}
			return nil
		}
		if err := readPage(res); err != nil {
			return nil, err
		}
		// Dense single-base tabs may have identical levels. Opposite ends of
		// the index can cover up to 200 IDs. Accept only verified coverage.
		if depth == 2 && res.Total > 100 && res.Total <= 200 {
			for _, dir := range []string{"asc", "desc"} {
				next := q
				next.Sort, next.SortDir = "indexed", dir
				tail, _, err := c.search(ctx, next)
				if err != nil {
					return nil, err
				}
				if tail.Total != res.Total {
					return nil, fmt.Errorf("trade index changed during collection")
				}
				if err := readPage(tail); err != nil {
					return nil, err
				}
				if len(found) == res.Total {
					break
				}
			}
		}
		if len(found) == res.Total {
			return found, nil
		}
		if res.Total <= 100 {
			return nil, fmt.Errorf("trade returned %d of %d listings", len(found), res.Total)
		}
		child := func(next EvaluateRequest, l, h int) error {
			ids, err := walk(next, depth+1, l, h)
			if err != nil {
				return err
			}
			for id := range ids {
				found[id] = true
			}
			return nil
		}
		switch depth {
		case 0:
			plan, err = partitions()
			if err != nil {
				return nil, err
			}
			for _, category := range plan.Categories {
				next := q
				next.Filters = append(slices.Clone(q.Filters), SelectedFilter{Group: "type_filters", ID: "category", Option: category})
				if err := child(next, lo, hi); err != nil {
					return nil, err
				}
				if len(found) >= res.Total {
					break
				}
			}
		case 1:
			// Search types actually seen in this category before consulting the
			// catalog for types absent from the first hundred results.
			var types []string
			for _, id := range res.Result {
				types = append(types, rows[id].Item.BaseType)
			}
			types = append(types, plan.Types...)
			tried := map[string]bool{}
			for _, base := range types {
				if base == "" || tried[base] {
					continue
				}
				tried[base] = true
				next := q
				next.BaseType = base
				if err := child(next, lo, hi); err != nil {
					return nil, err
				}
				if len(found) >= res.Total {
					break
				}
			}
		default:
			if lo == hi {
				return nil, fmt.Errorf("more than 100 identical %s listings at item level %d; use separate sentinel prices", q.BaseType, lo)
			}
			mid := (lo + hi) / 2
			for _, bounds := range [][2]int{{lo, mid}, {mid + 1, hi}} {
				a, b := float64(bounds[0]), float64(bounds[1])
				next := q
				next.Filters = append(slices.Clone(q.Filters), SelectedFilter{Group: "type_filters", ID: "ilvl", Min: &a, Max: &b})
				if err := child(next, bounds[0], bounds[1]); err != nil {
					return nil, err
				}
				if len(found) >= res.Total {
					break
				}
			}
		}
		if len(found) != res.Total {
			return nil, fmt.Errorf("trade partitions covered %d of %d listings; previous snapshot retained", len(found), res.Total)
		}
		return found, nil
	}
	_, err := walk(request, 0, 0, 100)
	if err != nil {
		return nil, err
	}
	out := make([]EvaluatedListing, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b EvaluatedListing) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}
