package collector

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestTimelineReportsOlderDailyHistory(t *testing.T) {
	items := []MarketItem{{Key: "divine"}, {Key: "chaos"}}
	stats := []DailyStats{
		{Stats: []DailyStat{{day(2), 100, 10}}},
		{Stats: []DailyStat{{day(2), 5, 1}}, More: true},
	}
	b, err := json.Marshal(BuildTimeline(items, stats, MarketHours{Complete: true}))
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		HistoryTruncated bool `json:"historyTruncated"`
	}
	if err := json.Unmarshal(b, &view); err != nil {
		t.Fatal(err)
	}
	if !view.HistoryTruncated {
		t.Fatal("older daily history missing from timeline response")
	}
}

func day(d int) time.Time { return time.Date(2026, 6, d, 0, 0, 0, 0, time.UTC) }

func TestLeagueStartSkipsPreLeagueTrickle(t *testing.T) {
	stats := []DailyStat{{day(1), 16, 3}, {day(2), 50, 180000}, {day(3), 60, 960000}, {day(4), 70, 2000000}}
	if got := LeagueStart(stats); !got.Equal(day(2)) {
		t.Fatal(got)
	}
	if got := LeagueStart(stats[:1]); !got.Equal(day(1)) {
		t.Fatal(got)
	}
	if !LeagueStart(nil).IsZero() {
		t.Fatal("start without records")
	}
}

func TestChainIndex(t *testing.T) {
	// a doubles on day 1; b falls by half on day 2 and is missing on day 3,
	// so day 3 moves by a alone; day 4 compares b only with day 3 (missing).
	a := []float64{10, 20, 20, 40, 40}
	b := []float64{4, 4, 2, 0, 8}
	got := ChainIndex([][]float64{a, b}, 5)
	want := []float64{100, 100 * math.Sqrt2, 100, 200, 200}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("day %d: %v, want %v (%v)", i, got[i], want[i], got)
		}
	}
	if got := ChainIndex(nil, 3); !reflect.DeepEqual(got, []float64{100, 100, 100}) {
		t.Fatal(got)
	}
	if got := ChainIndex(nil, 0); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestDailyVolumeAndMerge(t *testing.T) {
	base := day(10).Unix()
	old := []MarketHour{{base, 1, 9}, {base + 3600, 2, 9}, {base + 86400 - 3600, 3, 9}}
	fresh := []MarketHour{{base + 3600, 5, 9}, {base + 86400, 7, 9}, {base + 2*86400, 11, 9}}
	merged := MergeMarketHours(old, fresh)
	if len(merged) != 5 || merged[1].Volume != 5 || merged[0].Epoch != base || merged[4].Epoch != base+2*86400 {
		t.Fatalf("%+v", merged)
	}
	got := DailyVolume(merged, []time.Time{day(10), day(11)})
	if !reflect.DeepEqual(got, []float64{1 + 5 + 3, 7}) {
		t.Fatal(got)
	}
}

func TestBuildTimeline(t *testing.T) {
	items := []MarketItem{{ID: 291, Key: "divine", Name: "Divine Orb"}, {ID: 290, Key: "exalted", Name: "Exalted Orb"}, {ID: 287, Key: "chaos", Name: "Chaos Orb"}}
	stats := []DailyStats{
		{Stats: []DailyStat{{day(1), 10, 1}, {day(2), 100, 10000}, {day(3), 200, 10000}, {day(4), 400, 10000}}},
		{Stats: []DailyStat{{day(2), 1, 5000}, {day(3), 1, 5000}, {day(4), 1, 5000}}},
		{Stats: []DailyStat{{day(3), 5, 50}, {day(4), 5, 50}}},
	}
	hours := MarketHours{Hours: []MarketHour{{day(2).Unix(), 10, 0}, {day(4).Unix() + 7200, 30, 0}}, Complete: true}
	tl := BuildTimeline(items, stats, hours)
	if !tl.Start.Equal(day(2)) || len(tl.Market.Days) != 3 {
		t.Fatal(tl.Start, tl.Market.Days)
	}
	if !reflect.DeepEqual(tl.Market.Divine, []float64{100, 200, 400}) {
		t.Fatal(tl.Market.Divine)
	}
	if !reflect.DeepEqual(tl.Indices[0], []float64{100, 200, 400}) || !reflect.DeepEqual(tl.Indices[2], []float64{0, 100, 100}) {
		t.Fatal(tl.Indices)
	}
	// Basket of divine and chaos (exalted is the unit): day 1 doubles with
	// divine alone; day 2 is the mean of x2 and x1.
	if want := []float64{100, 200, 200 * math.Sqrt2}; math.Abs(tl.Basket[2]-want[2]) > 1e-9 || tl.Basket[1] != 200 {
		t.Fatal(tl.Basket)
	}
	if !reflect.DeepEqual(tl.Volume, []float64{10, 0, 30}) || !tl.VolumeFull {
		t.Fatal(tl.Volume)
	}
	// The replay map works on the timeline as on a week snapshot: divine
	// traded 100 x 10000 on day 0, exalted 1 x 5000.
	v := ViewMarket(tl.Market, MarketQuery{Day: 0, Base: "divine"})
	if len(v.Rows) != 2 || tl.Market.Items[v.Rows[0].Index].Key != "divine" {
		t.Fatalf("%+v", v.Rows)
	}
}
