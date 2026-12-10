package collector

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestEconomyHistoryCheckpoints(t *testing.T) {
	var h economyHistory
	err := json.Unmarshal([]byte(`{"PriceHistory":[
 {"Price":110,"Time":"2026-12-10T11:00:00Z","Quantity":3},
 {"Price":99,"Time":"2026-12-09T10:00:00Z","Quantity":1},
 {"Price":50,"Time":"2026-12-03T11:00:00Z","Quantity":1},
 {"Price":100,"Time":"2026-12-09T11:00:00Z","Quantity":1},
 {"Price":200,"Time":"2026-12-08T11:00:00Z","Quantity":0},
 {"Price":44,"Time":"2026-12-05T07:00:00Z","Quantity":1}]}`), &h)
	if err != nil {
		t.Fatal(err)
	}
	s := h.series(time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC))
	if s.Daily != [8]float64{50, 0, 0, 0, 0, 0, 100, 110} || s.Day == nil || math.Abs(*s.Day-10) > 1e-8 || s.Week == nil || math.Abs(*s.Week-120) > 1e-8 || s.Trend != nil {
		t.Fatalf("unexpected series: %+v", s)
	}
	if percentChange(0, 4) != nil || percentChange(4, 0) != nil || *percentChange(4, 3) != -25 {
		t.Fatal("incorrect missing or falling rate")
	}
}

func TestEconomyTrend(t *testing.T) {
	for _, factor := range []float64{1.05, 1, 0.9} {
		var prices [8]float64
		for _, day := range []int{2, 4, 6, 7} {
			prices[day] = 123 * math.Pow(factor, float64(day))
		}
		slope, span := trend(prices)
		if slope == nil || span != 5 || math.Abs(*slope-(factor-1)*100) > 1e-8 {
			t.Fatalf("factor=%v slope=%v span=%d", factor, slope, span)
		}
		prices[7] = 0
		if s, _ := trend(prices); s != nil {
			t.Fatal("trend without current observation")
		}
	}
}
