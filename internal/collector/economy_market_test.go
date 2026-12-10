package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

type marketTransport func(*http.Request) (*http.Response, error)

func (f marketTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchMarketEmptyIntermediatePage(t *testing.T) {
	client := &http.Client{Transport: marketTransport(func(r *http.Request) (*http.Response, error) {
		body := `{"Pages":3,"Items":[]}`
		switch r.URL.Query().Get("page") {
		case "1":
			body = `{"Pages":3,"Items":[{"ItemId":1,"ApiId":"omen","PriceLogs":[{"Price":1,"Quantity":2,"Time":"2026-06-01T00:00:00Z"}]}]}`
		case "2":
		default:
			return nil, fmt.Errorf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	s, err := FetchMarket(context.Background(), client, "Standard", "ritual", nil)
	if err != nil || len(s.Items) != 1 || !ViewMarket(s, MarketQuery{}).Truncated {
		t.Fatalf("items=%d truncated=%v err=%v", len(s.Items), s.Truncated, err)
	}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func checkLayout(t *testing.T, sizes []float64, w, h float64, rects []Rect) {
	t.Helper()
	total := 0.0
	for _, s := range sizes {
		total += s
	}
	covered := 0.0
	for i, r := range rects {
		if r.W <= 0 || r.H <= 0 || r.X < -1e-9 || r.Y < -1e-9 || r.X+r.W > w+1e-6 || r.Y+r.H > h+1e-6 {
			t.Fatalf("rect %d %+v outside %vx%v", i, r, w, h)
		}
		if want := sizes[i] / total * w * h; math.Abs(r.W*r.H-want) > want*1e-6+1e-6 {
			t.Fatalf("rect %d area %v, want %v", i, r.W*r.H, want)
		}
		covered += r.W * r.H
		for j := range i {
			o := rects[j]
			ix := math.Min(r.X+r.W, o.X+o.W) - math.Max(r.X, o.X)
			iy := math.Min(r.Y+r.H, o.Y+o.H) - math.Max(r.Y, o.Y)
			if ix > 1e-6 && iy > 1e-6 {
				t.Fatalf("rects %d and %d overlap: %+v %+v", j, i, o, r)
			}
		}
	}
	if !approx(covered, w*h) {
		t.Fatalf("covered %v of %v", covered, w*h)
	}
}

func TestSquarifyPaperExample(t *testing.T) {
	// The worked example of Bruls, Huizing and van Wijk: 6x4 with
	// 6, 6, 4, 3, 2, 2, 1. The first row is the two sixes in a 3-wide column.
	sizes := []float64{6, 6, 4, 3, 2, 2, 1}
	rects := Squarify(sizes, 0, 0, 6, 4)
	checkLayout(t, sizes, 6, 4, rects)
	if rects[0] != (Rect{0, 0, 3, 2}) || rects[1] != (Rect{0, 2, 3, 2}) {
		t.Fatalf("first row %+v %+v", rects[0], rects[1])
	}
	// 4 and 3 share the top row of the remaining 3x4 (height 7/3).
	if !approx(rects[2].Y, 0) || !approx(rects[3].Y, 0) || !approx(rects[2].H, 7.0/3) || !approx(rects[2].X, 3) {
		t.Fatalf("second row %+v %+v", rects[2], rects[3])
	}
	for i := 0; i < 5; i++ {
		if again := Squarify(sizes, 0, 0, 6, 4); !reflect.DeepEqual(again, rects) {
			t.Fatal("layout is not deterministic")
		}
	}
}

func TestSquarifyShapes(t *testing.T) {
	cases := [][]float64{
		{1},
		{5, 5},
		{100, 1, 1, 1, 1, 1, 1},
		{9, 8, 7, 6, 5, 4, 3, 2, 1, 0.5, 0.25},
	}
	for _, sizes := range cases {
		for _, box := range [][2]float64{{1000, 560}, {300, 900}} {
			rects := Squarify(sizes, 0, 0, box[0], box[1])
			checkLayout(t, sizes, box[0], box[1], rects)
		}
	}
	// Equal sizes in a square come out as squares.
	rects := Squarify([]float64{1, 1, 1, 1}, 0, 0, 2, 2)
	for _, r := range rects {
		if !approx(r.W, 1) || !approx(r.H, 1) {
			t.Fatalf("not square: %+v", rects)
		}
	}
	if r := Squarify(nil, 0, 0, 10, 10); len(r) != 0 {
		t.Fatal(r)
	}
}

func TestRelativeStrengthMath(t *testing.T) {
	// An item doubling in Exalted Orbs while the Divine Orb also doubled has
	// not moved in Divine Orbs.
	if c := DivineChange(10, 20, 100, 200); c == nil || !approx(*c, 0) {
		t.Fatal(c)
	}
	if c := DivineChange(10, 15, 100, 120); c == nil || !approx(*c, 25) {
		t.Fatal(c)
	}
	if DivineChange(10, 15, 0, 120) != nil || DivineChange(0, 15, 100, 120) != nil {
		t.Fatal("missing price produced a change")
	}
	up, ref := 10.0, 10.0
	if r := Relative(&up, &ref); r == nil || *r != 0 {
		t.Fatal(r)
	}
	up, ref = 32, 10
	if r := Relative(&up, &ref); r == nil || !approx(*r, 20) {
		t.Fatal(r)
	}
	if Relative(nil, &ref) != nil || Relative(&up, nil) != nil {
		t.Fatal("nil passed through")
	}
	if m := median([]float64{5, -1, 3, 100}); m == nil || *m != 4 {
		t.Fatal(m)
	}
	if m := median([]float64{5, -1, 3}); m == nil || *m != 3 {
		t.Fatal(m)
	}
}

func sampleSnapshot() MarketSnapshot {
	days := make([]time.Time, 4)
	for i := range days {
		days[i] = time.Date(2026, 12, 7+i, 0, 0, 0, 0, time.UTC)
	}
	return MarketSnapshot{
		Days:   days,
		Divine: []float64{100, 100, 100, 200},
		Items: []MarketItem{
			{Key: "divine", Prices: []float64{100, 100, 100, 200}, Volumes: []float64{10, 10, 10, 10}},
			{Key: "chaos", Prices: []float64{10, 10, 10, 30}, Volumes: []float64{100, 100, 100, 100}},
			{Key: "annul", Prices: []float64{50, 0, 50, 50}, Volumes: []float64{1, 0, 1, 1}},
			{Key: "dust", Prices: []float64{1, 1, 1, 1}, Volumes: []float64{1, 1, 1, 1}},
			{Key: "idle", Prices: []float64{1, 1, 1, 0}, Volumes: []float64{1, 1, 1, 0}},
		},
	}
}

func TestViewMarketStrength(t *testing.T) {
	s := sampleSnapshot()
	v := ViewMarket(s, MarketQuery{Day: -1, Window: 1, Base: "divine"})
	if v.DayIndex != 3 || len(v.Rows) != 4 {
		t.Fatalf("day %d rows %+v", v.DayIndex, v.Rows)
	}
	// Traded value first: chaos 3000, divine 2000, annul 50, dust 1.
	order := []string{}
	byKey := map[string]MarketRow{}
	for _, r := range v.Rows {
		order = append(order, s.Items[r.Index].Key)
		byKey[s.Items[r.Index].Key] = r
	}
	if !reflect.DeepEqual(order, []string{"chaos", "divine", "annul", "dust"}) {
		t.Fatal(order)
	}
	// In Divine Orbs: chaos 0.1 -> 0.15 = +50%, divine 0, annul 0.5 -> 0.25 = -50%.
	if c := byKey["chaos"]; !approx(*c.Strength, 50) || !approx(*c.Change, 200) {
		t.Fatalf("%+v", c)
	}
	if c := byKey["annul"]; !approx(*c.Strength, -50) || !approx(*c.Three, -50) {
		t.Fatalf("%+v", c)
	}
	if v.Up != 1 || v.Down != 2 || !approx(v.Traded, 3000+2000+50+1) {
		t.Fatalf("up %d down %d traded %v", v.Up, v.Down, v.Traded)
	}
	// Against the category median of Exalted Orb changes (200, 100, 0, 0;
	// idle has no price today): median 50, so chaos +200% is 3/1.5-1 = +100%.
	m := ViewMarket(s, MarketQuery{Day: -1, Window: 1, Base: "median"})
	if m.Median == nil || !approx(*m.Median, 50) {
		t.Fatal(m.Median)
	}
	for _, r := range m.Rows {
		if s.Items[r.Index].Key == "chaos" && !approx(*r.Strength, 100) {
			t.Fatalf("%+v", r)
		}
	}
	// 72 hours back on day 3 is day 0; annul is missing a day 2 earlier but
	// that does not matter to the 72-hour window.
	w := ViewMarket(s, MarketQuery{Day: 3, Window: 3, Base: "exalted"})
	for _, r := range w.Rows {
		if s.Items[r.Index].Key == "annul" && (r.Strength == nil || *r.Strength != 0) {
			t.Fatalf("%+v", r)
		}
	}
	// On day 2 annul's 24-hour change is missing (no trade on day 1).
	d2 := ViewMarket(s, MarketQuery{Day: 2, Window: 1, Base: "exalted"})
	for _, r := range d2.Rows {
		if s.Items[r.Index].Key == "annul" && r.Strength != nil {
			t.Fatalf("%+v", r)
		}
	}
}

func TestViewMarketFilterAndTiles(t *testing.T) {
	s := sampleSnapshot()
	// Divine at 200 ex: chaos 15 div, divine 10, annul 0.25, dust 0.005.
	v := ViewMarket(s, MarketQuery{MinTraded: 1, Day: -1, Top: 2, Width: 100, Height: 50})
	if len(v.Rows) != 2 || len(v.Tiles) != 2 {
		t.Fatalf("%+v %+v", v.Rows, v.Tiles)
	}
	a, b := v.Tiles[0], v.Tiles[1]
	if s.Items[a.Index].Key != "chaos" || !approx(a.Rect.W*a.Rect.H, 3000.0/5000*5000) || !approx(b.Rect.W*b.Rect.H, 2000.0/5000*5000) {
		t.Fatalf("%+v", v.Tiles)
	}
	q := ViewMarket(s, MarketQuery{Day: -1, Metric: "quantity"})
	if s.Items[q.Tiles[0].Index].Key != "chaos" || q.Tiles[0].Size != 100 {
		t.Fatalf("%+v", q.Tiles)
	}
	if !reflect.DeepEqual(ViewMarket(s, MarketQuery{Day: -1}), ViewMarket(s, MarketQuery{Day: -1})) {
		t.Fatal("view is not deterministic")
	}
}

func TestMarketFromPagesAlignsOnLatestTrade(t *testing.T) {
	var p scoutCategoryPage
	// Newest first with the leading days empty, as for a league that ended.
	err := json.Unmarshal([]byte(`{"CurrentPage":1,"Pages":1,"Items":[
	 {"ItemId":291,"ApiId":"divine","Text":"Divine Orb","CategoryApiId":"currency","PriceLogs":[null,null,
	  {"Price":350,"Time":"2026-12-07T00:00:00Z","Quantity":10},{"Price":340,"Time":"2026-12-06T00:00:00Z","Quantity":0},
	  {"Price":300,"Time":"2026-12-05T00:00:00Z","Quantity":5}]},
	 {"ItemId":287,"ApiId":"chaos","Text":"Chaos Orb","CategoryApiId":"currency","PriceLogs":[{"Price":7,"Time":"2026-12-07T00:00:00Z","Quantity":3}]},
	 {"ItemId":1,"ApiId":"sep","Text":"","PriceLogs":[]},
	 {"ItemId":2,"ApiId":"never","Text":"Never","PriceLogs":[null]}]}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	s := marketFromPages([]scoutCategoryPage{p})
	if len(s.Days) != MarketDays || !s.Days[MarketDays-1].Equal(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)) {
		t.Fatal(s.Days)
	}
	if len(s.Items) != 2 || s.Items[0].Key != "divine" {
		t.Fatalf("%+v", s.Items)
	}
	want := []float64{0, 0, 0, 0, 0, 300, 0, 350}
	if !reflect.DeepEqual(s.Items[0].Prices, want) || !reflect.DeepEqual(s.Divine, want) {
		t.Fatal(s.Items[0].Prices, s.Divine)
	}
	other := MarketSnapshot{Days: s.Days[3:]}
	other.SetDivine(s)
	if !reflect.DeepEqual(other.Divine, []float64{0, 0, 300, 0, 350}) {
		t.Fatal(other.Divine)
	}
}

func TestScoutLeaguePath(t *testing.T) {
	if got := scoutLeague(" Runes of Aldur "); got != "https://api.poe2scout.com/poe2/Leagues/Runes%20of%20Aldur" {
		t.Fatal(got)
	}
}
