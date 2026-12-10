package tradehistory

import (
	"fmt"
	"poe2filter/internal/trade"
	"testing"
	"time"
)

func TestReportLocalDatesWeeksAndRanking(t *testing.T) {
	zone := time.FixedZone("KST", 9*3600)
	sunday := time.Date(2026, 12, 6, 23, 30, 0, 0, zone).UTC()
	var sales []trade.HistorySale
	for _, v := range []struct {
		offset         time.Duration
		amount         float64
		currency, name string
	}{
		{-24 * time.Hour, 500, "ex", "outside"},
		{time.Hour, 2, "div", "ring"},
		{0, 4, "ex", "ring"},
		{2 * time.Hour, 3, "ex", "boots"},
		{3 * time.Hour, 10, "unknown", "unpriced"},
		{48 * time.Hour, 500, "ex", "outside"},
	} {
		sales = append(sales, trade.HistorySale{Time: sunday.Add(v.offset), Amount: v.amount, Currency: v.currency, Item: trade.HistoryItem{TypeLine: v.name}})
	}
	store := New(t.TempDir())
	for i := range sales {
		sales[i].ItemID = fmt.Sprint(i)
	}
	if _, err := store.Merge("L", sales, sunday); err != nil {
		t.Fatal(err)
	}
	report, err := store.Report("L", "2026-12-06", "2026-12-07", zone, func(a float64, c string) (float64, bool) {
		rates := map[string]float64{"ex": 1, "div": 10}
		r, ok := rates[c]
		return a * r, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Days) != 2 || report.Days[0] != (Period{"2026-12-06", 4, 4}) || report.Days[1] != (Period{"2026-12-07", 23, 27}) {
		t.Fatal(report.Days)
	}
	if len(report.Weeks) != 2 || report.Weeks[0] != (Period{"2026-11-30", 4, 4}) || report.Weeks[1] != (Period{"2026-12-07", 23, 27}) {
		t.Fatal(report.Weeks)
	}
	if len(report.Top) != 2 || report.Top[0] != (RankedItem{"ring", 24}) || report.Top[1] != (RankedItem{"boots", 3}) || report.Unpriced != 1 {
		t.Fatal(report)
	}
}
