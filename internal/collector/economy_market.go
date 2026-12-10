package collector

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// poe2scout accepts a league by its full name ("Runes of Aldur") or its short
// name ("runes"); the name with its spaces removed is refused (checked
// 2026-12-10: "runesofaldur" answered 400 "Invalid league.").
const scoutLeagueURL = "https://api.poe2scout.com/poe2/Leagues/%s"

func scoutLeague(league string) string {
	return fmt.Sprintf(scoutLeagueURL, url.PathEscape(strings.TrimSpace(league)))
}

// MarketCategories are poe2scout's currency categories, the items traded on
// the in-game Currency Exchange.
var MarketCategories = []string{
	"currency", "ritual", "essences", "runes", "fragments", "ultimatum", "expedition",
	"breach", "abyss", "delirium", "vaultkeys", "uncutgems", "lineagesupportgems",
	"incursion", "idol", "verisium", "vaal",
}

// MarketDays is how many daily bins a category snapshot holds; poe2scout's
// ByCategory endpoint returns at most eight data points.
const MarketDays = 8

// MarketItem is one item's daily Currency Exchange record. Prices are in
// Exalted Orbs per item; a zero marks a day without trades, never a price of
// zero. Volumes count the items traded that day.
type MarketItem struct {
	ID       int       `json:"id"`
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Korean   string    `json:"korean,omitempty"`
	Category string    `json:"category"`
	Prices   []float64 `json:"prices"`
	Volumes  []float64 `json:"volumes"`
}

// MarketSnapshot holds daily records aligned on Days (UTC midnights, oldest
// first). Divine is the Divine Orb's price in Exalted Orbs on each day.
type MarketSnapshot struct {
	Days      []time.Time  `json:"days"`
	Divine    []float64    `json:"divine"`
	Items     []MarketItem `json:"items"`
	Truncated bool         `json:"truncated,omitempty"`
}

type scoutPriceLog struct {
	Price    float64   `json:"Price"`
	Time     time.Time `json:"Time"`
	Quantity float64   `json:"Quantity"`
}

type scoutCategoryPage struct {
	CurrentPage int `json:"CurrentPage"`
	Pages       int `json:"Pages"`
	Items       []struct {
		ItemID        int              `json:"ItemId"`
		ApiId         string           `json:"ApiId"`
		Text          string           `json:"Text"`
		CategoryApiId string           `json:"CategoryApiId"`
		PriceLogs     []*scoutPriceLog `json:"PriceLogs"`
	} `json:"Items"`
}

// marketMaxPages bounds one category; 250 items a page covers every category
// seen so far in a single page (largest 2026-12-10: runes, 230 items).
const marketMaxPages = 4

// FetchMarket reads a category's daily prices and traded quantities for the
// last eight days that have trades. pause runs before every request after the
// first, to keep within poe2scout's rate limit.
func FetchMarket(ctx context.Context, c *http.Client, league, category string, pause func()) (MarketSnapshot, error) {
	var pages []scoutCategoryPage
	truncated := false
	for page := 1; ; page++ {
		if page > 1 && pause != nil {
			pause()
		}
		q := url.Values{"category": {category}, "page": {fmt.Sprint(page)}, "perPage": {"250"},
			"dataPoints": {fmt.Sprint(MarketDays)}, "frequencyHours": {"24"}, "referenceCurrency": {"exalted"}}
		var p scoutCategoryPage
		if err := getJSON(ctx, c, scoutLeague(league)+"/Currencies/ByCategory?"+q.Encode(), &p); err != nil {
			return MarketSnapshot{}, err
		}
		pages = append(pages, p)
		if p.Pages <= page || len(p.Items) == 0 {
			break
		}
		if page == marketMaxPages {
			truncated = true
			break
		}
	}
	s := marketFromPages(pages)
	if len(s.Items) == 0 {
		return MarketSnapshot{}, fmt.Errorf("no traded items in %q for %q", category, league)
	}
	s.Truncated = truncated
	return s, nil
}

// marketFromPages aligns the logs on the latest traded day, so a league that
// has ended still shows its last week rather than empty bins up to today.
func marketFromPages(pages []scoutCategoryPage) MarketSnapshot {
	var latest time.Time
	for _, p := range pages {
		for _, it := range p.Items {
			for _, l := range it.PriceLogs {
				if l != nil && l.Quantity > 0 && l.Price > 0 && l.Time.After(latest) {
					latest = l.Time
				}
			}
		}
	}
	var s MarketSnapshot
	if latest.IsZero() {
		return s
	}
	last := latest.UTC().Truncate(24 * time.Hour)
	s.Days = make([]time.Time, MarketDays)
	for i := range s.Days {
		s.Days[i] = last.AddDate(0, 0, i-(MarketDays-1))
	}
	seen := map[string]bool{}
	for _, p := range pages {
		for _, it := range p.Items {
			if it.ItemID <= 0 || it.ApiId == "" || it.ApiId == "sep" || seen[it.ApiId] {
				continue
			}
			item := MarketItem{ID: it.ItemID, Key: it.ApiId, Name: strings.TrimSpace(it.Text), Category: it.CategoryApiId,
				Prices: make([]float64, MarketDays), Volumes: make([]float64, MarketDays)}
			traded := false
			for _, l := range it.PriceLogs {
				if l == nil || l.Quantity <= 0 || l.Price <= 0 {
					continue
				}
				d := dayIndex(s.Days, l.Time)
				if d < 0 {
					continue
				}
				item.Prices[d], item.Volumes[d] = l.Price, l.Quantity
				traded = true
			}
			if traded {
				seen[it.ApiId] = true
				s.Items = append(s.Items, item)
			}
		}
	}
	s.Divine = make([]float64, MarketDays)
	for _, it := range s.Items {
		if it.Key == "divine" {
			copy(s.Divine, it.Prices)
		}
	}
	return s
}

// dayIndex finds the bin of days that contains t, or -1.
func dayIndex(days []time.Time, t time.Time) int {
	if len(days) == 0 {
		return -1
	}
	d := int(math.Floor(t.UTC().Sub(days[0]).Hours() / 24))
	if d < 0 || d >= len(days) {
		return -1
	}
	return d
}

// SetDivine copies the Divine Orb's daily price from another snapshot (the
// currency category) onto matching days.
func (s *MarketSnapshot) SetDivine(from MarketSnapshot) {
	s.Divine = make([]float64, len(s.Days))
	for i, day := range s.Days {
		if j := dayIndex(from.Days, day); j >= 0 && j < len(from.Divine) {
			s.Divine[i] = from.Divine[j]
		}
	}
}

// MarketQuery selects what a MarketView shows.
type MarketQuery struct {
	// Day is an index into Days; out of range means the latest day.
	Day int `json:"day"`
	// Window is the change window in days: 1 (24 hours) or 3 (72 hours).
	Window int `json:"window"`
	// Base is what change is measured against: "divine", "exalted", or
	// "median" (the category's median change in Exalted Orbs).
	Base string `json:"base"`
	// Metric sizes the map: "value" (Exalted Orbs traded) or "quantity".
	Metric string `json:"metric"`
	// MinTraded drops items with less than this many Divine Orbs traded on
	// the day (Exalted Orbs when the Divine Orb's price is unknown).
	MinTraded float64 `json:"minTraded"`
	// Top is how many items the map shows; 0 means 20.
	Top    int     `json:"top"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// MarketRow is one item on the chosen day. Changes are percentages; nil means
// a missing price at either end of the window.
type MarketRow struct {
	Index    int      `json:"index"`
	Price    float64  `json:"price"`
	Traded   float64  `json:"traded"` // Exalted Orbs
	Quantity float64  `json:"quantity"`
	Change   *float64 `json:"change"`   // in Exalted Orbs over the window
	Strength *float64 `json:"strength"` // against Base over the window
	Day      *float64 `json:"day"`      // against Base over 24 hours
	Three    *float64 `json:"three"`    // against Base over 72 hours
}

// MarketTile places a row's item on the map.
type MarketTile struct {
	Index int     `json:"index"`
	Rect  Rect    `json:"rect"`
	Size  float64 `json:"size"`
}

type MarketView struct {
	MarketSnapshot
	DayIndex int          `json:"dayIndex"`
	Median   *float64     `json:"median"`
	Rows     []MarketRow  `json:"rows"`
	Tiles    []MarketTile `json:"tiles"`
	Up       int          `json:"up"`
	Down     int          `json:"down"`
	Traded   float64      `json:"traded"`
}

// ViewMarket computes the rows (traded value first), the map and the
// relative strength for one day of a snapshot.
func ViewMarket(s MarketSnapshot, q MarketQuery) MarketView {
	v := MarketView{MarketSnapshot: s, DayIndex: q.Day}
	n := len(s.Days)
	if n == 0 {
		return v
	}
	if v.DayIndex < 0 || v.DayIndex >= n {
		v.DayIndex = n - 1
	}
	d := v.DayIndex
	window := 1
	if q.Window == 3 {
		window = 3
	}
	divine := func(day int) float64 {
		if day >= 0 && day < len(s.Divine) {
			return s.Divine[day]
		}
		return 0
	}
	// The category median uses every item, not only the filtered ones, so a
	// filter does not move the yardstick.
	medians := map[int]*float64{}
	for _, k := range []int{1, 3} {
		var changes []float64
		for _, it := range s.Items {
			if c := Change(at(it.Prices, d-k), at(it.Prices, d)); c != nil {
				changes = append(changes, *c)
			}
		}
		medians[k] = median(changes)
	}
	v.Median = medians[window]
	strength := func(it MarketItem, k int) *float64 {
		before, after := at(it.Prices, d-k), at(it.Prices, d)
		switch q.Base {
		case "exalted":
			return Change(before, after)
		case "median":
			return Relative(Change(before, after), medians[k])
		default:
			return DivineChange(before, after, divine(d-k), divine(d))
		}
	}
	for i, it := range s.Items {
		price, qty := at(it.Prices, d), at(it.Volumes, d)
		if price <= 0 || qty <= 0 {
			continue
		}
		traded := price * qty
		limit := traded
		if dv := divine(d); dv > 0 {
			limit = traded / dv
		}
		if limit < q.MinTraded {
			continue
		}
		row := MarketRow{Index: i, Price: price, Traded: traded, Quantity: qty,
			Change: Change(at(it.Prices, d-window), price), Day: strength(it, 1), Three: strength(it, 3)}
		row.Strength = row.Day
		if window == 3 {
			row.Strength = row.Three
		}
		if row.Strength != nil && *row.Strength > 0 {
			v.Up++
		} else if row.Strength != nil && *row.Strength < 0 {
			v.Down++
		}
		v.Traded += traded
		v.Rows = append(v.Rows, row)
	}
	sort.SliceStable(v.Rows, func(a, b int) bool {
		if v.Rows[a].Traded != v.Rows[b].Traded {
			return v.Rows[a].Traded > v.Rows[b].Traded
		}
		return s.Items[v.Rows[a].Index].Key < s.Items[v.Rows[b].Index].Key
	})
	v.Tiles = marketTiles(s, v.Rows, q)
	return v
}

func marketTiles(s MarketSnapshot, rows []MarketRow, q MarketQuery) []MarketTile {
	top := q.Top
	if top <= 0 {
		top = 20
	}
	w, h := q.Width, q.Height
	if w <= 0 || h <= 0 {
		w, h = 1000, 560
	}
	var tiles []MarketTile
	for _, r := range rows {
		size := r.Traded
		if q.Metric == "quantity" {
			size = r.Quantity
		}
		if size > 0 {
			tiles = append(tiles, MarketTile{Index: r.Index, Size: size})
		}
	}
	sort.SliceStable(tiles, func(a, b int) bool {
		if tiles[a].Size != tiles[b].Size {
			return tiles[a].Size > tiles[b].Size
		}
		return s.Items[tiles[a].Index].Key < s.Items[tiles[b].Index].Key
	})
	if len(tiles) > top {
		tiles = tiles[:top]
	}
	sizes := make([]float64, len(tiles))
	for i, t := range tiles {
		sizes[i] = t.Size
	}
	for i, r := range Squarify(sizes, 0, 0, w, h) {
		tiles[i].Rect = r
	}
	return tiles
}

func at(values []float64, i int) float64 {
	if i < 0 || i >= len(values) {
		return 0
	}
	return values[i]
}

// Change is the percentage change from before to after; nil when either is
// missing.
func Change(before, after float64) *float64 {
	return percentChange(before, after)
}

// DivineChange is the change of a price quoted in Exalted Orbs once both
// ends are converted to Divine Orbs.
func DivineChange(before, after, divineBefore, divineAfter float64) *float64 {
	if divineBefore <= 0 || divineAfter <= 0 {
		return nil
	}
	return percentChange(before/divineBefore, after/divineAfter)
}

// Relative is a change measured against a reference change: +10% against a
// market that rose 10% is 0%.
func Relative(change, reference *float64) *float64 {
	if change == nil || reference == nil || *reference <= -100 {
		return nil
	}
	r := ((1+*change/100)/(1+*reference/100) - 1) * 100
	if math.Abs(r) < 1e-9 {
		r = 0
	}
	return &r
}

func median(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	v := append([]float64(nil), values...)
	sort.Float64s(v)
	m := v[len(v)/2]
	if len(v)%2 == 0 {
		m = (v[len(v)/2-1] + m) / 2
	}
	return &m
}

// Rect is a treemap cell.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Squarify lays sizes (largest first, all positive) into the rectangle with
// the squarified treemap algorithm (Bruls, Huizing and van Wijk, 2000): each
// row grows along the shorter side while that keeps its worst aspect ratio
// from getting worse. Areas are proportional to sizes; the same input always
// gives the same layout.
func Squarify(sizes []float64, x, y, w, h float64) []Rect {
	rects := make([]Rect, len(sizes))
	total := 0.0
	for _, s := range sizes {
		total += s
	}
	if total <= 0 || w <= 0 || h <= 0 {
		return rects
	}
	area := make([]float64, len(sizes))
	for i, s := range sizes {
		area[i] = s * w * h / total
	}
	worst := func(row []float64, sum, side float64) float64 {
		hi, lo := row[0], row[len(row)-1]
		s2, side2 := sum*sum, side*side
		return math.Max(side2*hi/s2, s2/(side2*lo))
	}
	for i := 0; i < len(area); {
		side := math.Min(w, h)
		j, sum := i+1, area[i]
		best := worst(area[i:j], sum, side)
		for j < len(area) {
			next := worst(area[i:j+1], sum+area[j], side)
			if next > best {
				break
			}
			sum += area[j]
			best = next
			j++
		}
		if j == len(area) {
			// The last row takes whatever is left, absorbing rounding.
			sum = w * h
		}
		if w >= h {
			cw := math.Min(sum/h, w)
			yy := y
			for k := i; k < j; k++ {
				hh := area[k] / cw
				if k == j-1 {
					hh = y + h - yy
				}
				rects[k] = Rect{x, yy, cw, hh}
				yy += hh
			}
			x, w = x+cw, w-cw
		} else {
			rh := math.Min(sum/w, h)
			xx := x
			for k := i; k < j; k++ {
				ww := area[k] / rh
				if k == j-1 {
					ww = x + w - xx
				}
				rects[k] = Rect{xx, y, ww, rh}
				xx += ww
			}
			y, h = y+rh, h-rh
		}
		i = j
	}
	return rects
}
