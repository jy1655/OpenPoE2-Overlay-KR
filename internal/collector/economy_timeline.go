package collector

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"time"
)

// TimelineKeys are the currencies the league timeline follows, the ones
// most traded on the Currency Exchange. The Exalted Orb is the unit, so it
// has no price index of its own, but it is on the replay map.
var TimelineKeys = []string{"divine", "exalted", "chaos", "annul", "alch", "regal", "vaal", "gcp", "artificers", "mirror"}

// DailyStat is one day of an item's Currency Exchange record from poe2scout:
// the closing price in Exalted Orbs and the number of items traded.
type DailyStat struct {
	Day    time.Time `json:"day"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
}

// DailyStats holds an item's whole record; More reports that poe2scout has
// older days than were asked for.
type DailyStats struct {
	Stats []DailyStat `json:"stats"`
	More  bool        `json:"more,omitempty"`
}

// timelineMaxDays covers a league of more than a year in one request.
const timelineMaxDays = 400

// FetchDailyStats reads an item's daily record up to today.
func FetchDailyStats(ctx context.Context, c *http.Client, league string, id int) (DailyStats, error) {
	var resp struct {
		DailyStats []struct {
			Time   string  `json:"Time"`
			Close  float64 `json:"Close"`
			Volume float64 `json:"Volume"`
		} `json:"DailyStats"`
		HasMore bool `json:"HasMore"`
	}
	q := url.Values{"dayCount": {fmt.Sprint(timelineMaxDays)}}
	if err := getJSON(ctx, c, fmt.Sprintf("%s/Items/%d/DailyStatsHistory?%s", scoutLeague(league), id, q.Encode()), &resp); err != nil {
		return DailyStats{}, err
	}
	var out DailyStats
	for _, s := range resp.DailyStats {
		day, err := time.Parse("2006-01-02", s.Time)
		if err != nil || s.Close <= 0 {
			continue
		}
		out.Stats = append(out.Stats, DailyStat{Day: day, Close: s.Close, Volume: s.Volume})
	}
	sort.Slice(out.Stats, func(a, b int) bool { return out.Stats[a].Day.Before(out.Stats[b].Day) })
	out.More = resp.HasMore
	if len(out.Stats) == 0 {
		return out, fmt.Errorf("no daily record for item %d in %q", id, league)
	}
	return out, nil
}

// MarketHour is the exchange-wide traded value and market capitalisation in
// Exalted Orbs for the hour starting at Epoch (Unix seconds).
type MarketHour struct {
	Epoch  int64   `json:"t"`
	Volume float64 `json:"v"`
	Cap    float64 `json:"c"`
}

// MarketHours is the stored hourly series, oldest first. Complete is false
// when paging stopped before reaching the requested start.
type MarketHours struct {
	Hours    []MarketHour `json:"hours"`
	Complete bool         `json:"complete"`
}

// marketHourPages bounds one refresh: 1000 hours a page, so ten pages reach
// back more than a year.
const marketHourPages = 10

// FetchMarketHours pages poe2scout's hourly exchange snapshots back from the
// newest until it reaches the hours it already has, the start (Unix seconds),
// or the page limit. pause runs before every request after the first.
func FetchMarketHours(ctx context.Context, c *http.Client, league string, known MarketHours, start int64, pause func()) (MarketHours, error) {
	newest := int64(0)
	if n := len(known.Hours); n > 0 {
		newest = known.Hours[n-1].Epoch
	}
	var fetched []MarketHour
	end := int64(0)
	reached := false
	for page := 0; page < marketHourPages; page++ {
		if page > 0 && pause != nil {
			pause()
		}
		q := url.Values{"limit": {"1000"}}
		if end > 0 {
			q.Set("endEpoch", fmt.Sprint(end)) // exclusive
		}
		var resp struct {
			Data []struct {
				Epoch     int64   `json:"Epoch"`
				MarketCap float64 `json:"MarketCap"`
				Volume    float64 `json:"Volume"`
			} `json:"Data"`
			Meta struct {
				HasMore bool `json:"HasMore"`
			} `json:"Meta"`
		}
		if err := getJSON(ctx, c, scoutLeague(league)+"/SnapshotHistory?"+q.Encode(), &resp); err != nil {
			return MarketHours{}, err
		}
		oldest := int64(math.MaxInt64)
		for _, d := range resp.Data {
			fetched = append(fetched, MarketHour{Epoch: d.Epoch, Volume: d.Volume, Cap: d.MarketCap})
			oldest = min(oldest, d.Epoch)
		}
		// Overlap a day with what is stored: the latest hours may have been
		// stored before poe2scout finished them.
		if !resp.Meta.HasMore || len(resp.Data) == 0 || oldest <= start || (newest > 0 && oldest <= newest-86400) {
			reached = true
			break
		}
		if end > 0 && oldest >= end {
			break // no progress
		}
		end = oldest
	}
	merged := MergeMarketHours(known.Hours, fetched)
	complete := reached && (newest == 0 || known.Complete)
	return MarketHours{Hours: merged, Complete: complete}, nil
}

// MergeMarketHours joins two hourly series, newer values winning, oldest
// first.
func MergeMarketHours(old, fresh []MarketHour) []MarketHour {
	byEpoch := map[int64]MarketHour{}
	for _, h := range old {
		byEpoch[h.Epoch] = h
	}
	for _, h := range fresh {
		byEpoch[h.Epoch] = h
	}
	out := make([]MarketHour, 0, len(byEpoch))
	for _, h := range byEpoch {
		out = append(out, h)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Epoch < out[b].Epoch })
	return out
}

// DailyVolume sums the hourly traded value into the given UTC days.
func DailyVolume(hours []MarketHour, days []time.Time) []float64 {
	out := make([]float64, len(days))
	for _, h := range hours {
		if d := dayIndex(days, time.Unix(h.Epoch, 0)); d >= 0 {
			out[d] += h.Volume
		}
	}
	return out
}

// LeagueStart is the first day on which the item traded at least 0.1% of its
// busiest day: poe2scout records a few trades before a league opens.
func LeagueStart(stats []DailyStat) time.Time {
	peak := 0.0
	for _, s := range stats {
		peak = math.Max(peak, s.Volume)
	}
	for _, s := range stats {
		if peak > 0 && s.Volume >= peak*0.001 {
			return s.Day
		}
	}
	if len(stats) > 0 {
		return stats[0].Day
	}
	return time.Time{}
}

// ChainIndex joins the daily price changes of several items into one index
// starting at 100. Each day moves by the geometric mean of the changes of the
// items priced on both that day and the day before, so an item missing a day
// neither drags the index nor jumps it. Days before any change keep 100; days
// without any comparable pair keep the previous value.
func ChainIndex(prices [][]float64, days int) []float64 {
	out := make([]float64, days)
	if days == 0 {
		return out
	}
	out[0] = 100
	last := make([]float64, len(prices))
	for i, p := range prices {
		last[i] = at(p, 0)
	}
	for d := 1; d < days; d++ {
		sum, n := 0.0, 0
		for i, p := range prices {
			now := at(p, d)
			if now > 0 && last[i] > 0 && at(p, d-1) > 0 {
				sum += math.Log(now / last[i])
				n++
			}
			if now > 0 {
				last[i] = now
			}
		}
		out[d] = out[d-1]
		if n > 0 {
			out[d] *= math.Exp(sum / float64(n))
		}
	}
	return out
}

// Timeline is the league since its start: the key currencies' daily records
// (as a snapshot, so a day can be replayed on the map), each one's price
// index, their chained basket index and the exchange-wide traded value.
type Timeline struct {
	Start            time.Time      `json:"start"`
	Market           MarketSnapshot `json:"market"`
	Indices          [][]float64    `json:"indices"`
	Basket           []float64      `json:"basket"`
	Volume           []float64      `json:"volume"`
	VolumeFull       bool           `json:"volumeFull"`
	HistoryTruncated bool           `json:"historyTruncated"`
}

// BuildTimeline aligns the items' daily records from the league start to the
// last recorded day. items carries names; stats[i] belongs to items[i].
func BuildTimeline(items []MarketItem, stats []DailyStats, hours MarketHours) Timeline {
	var tl Timeline
	var last time.Time
	for i, it := range items {
		if i < len(stats) && stats[i].More {
			tl.HistoryTruncated = true
		}
		if it.Key == "divine" && i < len(stats) {
			tl.Start = LeagueStart(stats[i].Stats)
		}
		if i < len(stats) && len(stats[i].Stats) > 0 {
			if d := stats[i].Stats[len(stats[i].Stats)-1].Day; d.After(last) {
				last = d
			}
		}
	}
	if last.IsZero() {
		return tl
	}
	if tl.Start.IsZero() || tl.Start.After(last) {
		tl.Start = last
		for i := range items {
			if i < len(stats) && len(stats[i].Stats) > 0 && stats[i].Stats[0].Day.Before(tl.Start) {
				tl.Start = stats[i].Stats[0].Day
			}
		}
	}
	n := int(last.Sub(tl.Start).Hours()/24) + 1
	days := make([]time.Time, n)
	for i := range days {
		days[i] = tl.Start.AddDate(0, 0, i)
	}
	tl.Market = MarketSnapshot{Days: days, Divine: make([]float64, n)}
	var priced [][]float64
	for i, it := range items {
		row := MarketItem{ID: it.ID, Key: it.Key, Name: it.Name, Korean: it.Korean, Category: it.Category,
			Prices: make([]float64, n), Volumes: make([]float64, n)}
		if i < len(stats) {
			for _, s := range stats[i].Stats {
				if d := dayIndex(days, s.Day); d >= 0 {
					row.Prices[d], row.Volumes[d] = s.Close, s.Volume
				}
			}
		}
		if row.Key == "divine" {
			copy(tl.Market.Divine, row.Prices)
		}
		tl.Market.Items = append(tl.Market.Items, row)
		index := make([]float64, n)
		base := 0.0
		for d, p := range row.Prices {
			if p > 0 && base == 0 {
				base = p
			}
			if p > 0 {
				index[d] = p / base * 100
			}
		}
		tl.Indices = append(tl.Indices, index)
		if row.Key != "exalted" {
			priced = append(priced, row.Prices)
		}
	}
	tl.Basket = ChainIndex(priced, n)
	tl.Volume = DailyVolume(hours.Hours, days)
	tl.VolumeFull = hours.Complete
	return tl
}
