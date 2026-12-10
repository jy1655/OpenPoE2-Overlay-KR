package tradehistory

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/trade"
)

func sale(id string, at time.Time, amount float64, currency string) trade.HistorySale {
	return trade.HistorySale{ItemID: id, Time: at, Amount: amount, Currency: currency}
}

func TestMergeKeepsEverySaleOnceNewestFirst(t *testing.T) {
	t0 := time.Date(2026, 10, 14, 8, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	s := New(dir)
	first := []trade.HistorySale{sale("a", t0, 2, "divine"), sale("b", t0.Add(-time.Hour), 40, "chaos")}
	if n, err := s.Merge("L", first, t0); err != nil || n != 2 {
		t.Fatalf("first merge: %d %v", n, err)
	}
	// The site's next answer overlaps the last one; the same item sold
	// again later is a new sale.
	second := []trade.HistorySale{sale("a", t0.Add(2*time.Hour), 3, "divine"), sale("a", t0, 2, "divine")}
	if n, _ := s.Merge("L", second, t0.Add(2*time.Hour)); n != 1 {
		t.Fatalf("second merge added %d, want 1", n)
	}
	got, fetched, err := New(dir).Read("L")
	if err != nil {
		t.Fatal(err)
	} // read back from the file
	if len(got) != 3 || !got[0].Time.Equal(t0.Add(2*time.Hour)) || got[2].ItemID != "b" {
		t.Fatalf("sales %+v", got)
	}
	if other, _, err := New(dir).Read("Other"); err != nil || len(other) != 0 {
		t.Fatal("leagues are kept apart")
	}
	if !fetched.Equal(t0.Add(2 * time.Hour)) {
		t.Fatal("fetch time not kept")
	}
}

func TestSumConvertsAtTodaysRatesAndKeepsUnknownCurrencies(t *testing.T) {
	t0 := time.Date(2026, 10, 14, 8, 0, 0, 0, time.UTC)
	sales := []trade.HistorySale{
		sale("a", t0, 2, "divine"),
		sale("b", t0.Add(-time.Hour), 40, "chaos"),
		sale("c", t0.Add(-2*time.Hour), 5, "mystery"),
		sale("d", t0.Add(-48*time.Hour), 1, "divine"),
	}
	rates := map[string]float64{"divine": 700, "chaos": 20, "exalted": 1}
	toEx := func(amount float64, cur string) (float64, bool) {
		r, ok := rates[cur]
		return amount * r, ok
	}
	all := Sum(sales, time.Time{}, toEx)
	// 2×700 + 40×20 + 1×700
	if all.Count != 4 || math.Abs(all.ValueEx-2900) > 1e-9 || all.Unpriced["mystery"] != 5 {
		t.Fatalf("all %+v", all)
	}
	recent := Sum(sales, t0.Add(-90*time.Minute), toEx)
	if recent.Count != 2 || math.Abs(recent.ValueEx-2200) > 1e-9 || recent.Unpriced != nil {
		t.Fatalf("recent %+v", recent)
	}
}

func TestLegacyImportClearAndHostIsolation(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)
	kakao := New(filepath.Join(dir, "kakao"))
	at := time.Now().UTC()
	item := sale("a", at, 1, "divine")
	legacy := map[string]any{"version": 1, "leagues": map[string][]trade.HistorySale{"L": {item}}, "fetched": map[string]time.Time{"L": at}}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(store.dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(store.dir, "trade_history.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if n, err := store.Merge("L", []trade.HistorySale{item}, at); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := kakao.Merge("L", []trade.HistorySale{item}, at); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err = store.Clear(); err != nil {
		t.Fatal(err)
	}
	if rows, _, err := New(dir).Read("L"); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if rows, _, err := kakao.Read("L"); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
}

func TestArchiveSizeCapKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)
	store.limit = 192 << 10
	var batch []trade.HistorySale
	for i := 0; i < 350; i++ {
		item := sale(fmt.Sprint(i), time.Unix(int64(i), 0), 1, "exalted")
		item.Item.Mods = []string{strings.Repeat("a", 1000)}
		batch = append(batch, item)
	}
	if _, err := store.Merge("L", batch, time.Now()); err != nil {
		t.Fatal(err)
	}
	rows, _, err := store.Read("L")
	if err != nil || len(rows) == 0 || len(rows) == len(batch) || rows[0].ItemID != "349" {
		t.Fatalf("retained %d, err=%v", len(rows), err)
	}
	info, err := os.Stat(filepath.Join(store.dir, "trade_history.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > int64(store.limit) {
		t.Fatalf("archive size %d > %d", info.Size(), store.limit)
	}
}

func TestOverlappingFetchesBeyondSiteLimit(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)
	var batch []trade.HistorySale
	for i := 0; i < 170; i++ {
		batch = append(batch, sale(fmt.Sprint(i), time.Unix(int64(i), 0), 1, "exalted"))
	}
	if n, err := store.Merge("L", batch[:100], time.Now()); n != 100 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := store.Merge("L", batch[70:], time.Now()); n != 70 || err != nil {
		t.Fatal(n, err)
	}
	rows, _, err := New(dir).Read("L")
	if err != nil || len(rows) != 170 {
		t.Fatal(len(rows), err)
	}
}
