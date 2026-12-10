package app

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

type observationTransport struct{}

func (observationTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"result":[{"id":"1234567890abcdef","listing":{"indexed":"2026-12-10T00:00:00Z","price":{"amount":24,"currency":"exalted"},"account":{"name":"private-seller","lastCharacterName":"private-character"},"whisper":"private-whisper","hideout_token":"private-token","stash":{"name":"private-tab"}},"item":{"league":"Test","baseType":"루비 반지","rarity":"희귀","ilvl":83,"identified":true,"name":"private-name","extended":{"text":"private-raw","hashes":{"implicit":[["implicit.stat_2",[0]]]}},"explicitMods":[{"hash":"stat.explicit.stat_1","description":"-12 private-description"}]}}]}`
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestFetchedObservationPrivacyAndDeletion(t *testing.T) {
	// Exercise the actual page, live-token and anonymous comparable fetch paths.
	original := http.DefaultTransport
	http.DefaultTransport = observationTransport{}
	t.Cleanup(func() { http.DefaultTransport = original })
	s := AppService{meta: Meta{DataDir: t.TempDir(), Version: "v-test"}}
	client := trade.NewInteractiveClient(edition.Kakao(), "Test", 1)
	client.SetKakaoSession("private-session")
	client.Observe = s.observeListings
	fetch := func(c *trade.Client) {
		t.Helper()
		if _, err := c.FetchEvaluated(t.Context(), "q", []string{"1234567890abcdef"}); err != nil {
			t.Fatal(err)
		}
	}
	fetch(client)
	if _, err := os.Stat(s.observationPath()); !os.IsNotExist(err) {
		t.Fatalf("disabled observation created file: %v", err)
	}
	s.overlaySettings.ObserveListings = true
	fetch(client.PublicReader())
	if _, err := client.FetchLiveToken(t.Context(), "live-token"); err != nil {
		t.Fatal(err)
	}
	n, err := s.ObservationCount()
	if err != nil || n != 1 {
		t.Fatalf("count=%d err=%v", n, err)
	}
	db, err := sql.Open("sqlite", s.observationPath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT * FROM observations")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	wantCols := strings.Fields("listing_id league host class base ilvl rarity identified stats price_ex listed version")
	if !slices.Equal(cols, wantCols) {
		t.Fatalf("observation columns %v", cols)
	}
	vals := make([]any, len(cols))
	dst := make([]any, len(cols))
	for i := range vals {
		dst[i] = &vals[i]
	}
	if !rows.Next() {
		t.Fatal("missing listing")
	}
	if err := rows.Scan(dst...); err != nil {
		t.Fatal(err)
	}
	want := `[1234567890abcdef Test kakao Rings Ruby Ring 83 rare 1 {"explicit.stat_1":[-12],"implicit.stat_2":null} 24 1796860800 v-test]`
	if got := fmt.Sprint(vals); got != want {
		t.Fatalf("persisted listing: %s", got)
	}
	rows.Close()
	db.Close()
	s.overlaySettings.ObserveListings = false
	if err := s.ClearObservations(); err != nil {
		t.Fatal(err)
	}
	fetch(client)
	if n, err := s.ObservationCount(); n != 0 || err != nil {
		t.Fatalf("after delete: %d %v", n, err)
	}
}

func TestObservationRetentionAndFetchRates(t *testing.T) {
	s := AppService{meta: Meta{DataDir: t.TempDir()}}
	rows := []trade.Observation{}
	for i := range 5 {
		rows = append(rows, trade.Observation{ID: fmt.Sprint(i), Base: "Ruby Ring", League: "A", Currency: "divine", Amount: 2})
	}
	rates := prices.Snapshot{League: "A", Rates: prices.Rates{DivineEx: 11}}
	save := func(rows []trade.Observation) {
		t.Helper()
		if err := saveObservations(s.observationPath(), "international", "v", "", rows, &rates, 3); err != nil {
			t.Fatal(err)
		}
	}
	save(rows[:3])
	rates.Rates.DivineEx = 15
	save(rows[2:])
	rows[0].League = "B"
	save(rows[:1])
	db, err := sql.Open("sqlite", s.observationPath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var got string
	err = db.QueryRow("SELECT group_concat(listing_id || '=' || price_ex) FROM (SELECT * FROM observations ORDER BY rowid)").Scan(&got)
	if err != nil || got != "2=22.0,3=30.0,4=30.0" {
		t.Fatalf("rolling rows %s: %v", got, err)
	}
}

func TestLocalImpactCohorts(t *testing.T) {
	s := AppService{meta: Meta{DataDir: t.TempDir()}}
	const id = "explicit.stat_1"
	var rows []trade.Observation
	add := func(base string, n int, ratio float64) {
		for i := range 2 * n {
			o := trade.Observation{ID: fmt.Sprint(len(rows)), Class: "Rings", Base: base, Level: 84, Rarity: "rare", Identified: true, League: "A", Currency: "exalted", Amount: 10, Stats: map[string][]float64{}}
			if i < n {
				o.Stats[id] = []float64{20}
				o.Amount *= ratio
			}
			rows = append(rows, o)
		}
	}
	add("Ruby Ring", 10, 2)
	add("Grasping Ring", 9, 4)
	for i := range 9 {
		rows[i].Stats["explicit.stat_99"] = []float64{1}
	}
	for i := range 4 {
		other := rows[0]
		other.ID = fmt.Sprint(len(rows))
		other.Amount = 1
		switch i {
		case 0:
			other.Level = 90
		case 1:
			other.League = "B"
		case 2:
			other.Rarity = "magic"
		case 3:
			other.Identified = false
		}
		rows = append(rows, other)
	}
	if err := saveObservations(s.observationPath(), "kakao", "v", "", rows, nil, 200); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", s.observationPath())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, tc := range []struct {
		base, host string
		ratio      float64
		n          int
	}{{"Ruby Ring", "kakao", 2, 20}, {"Grasping Ring", "kakao", 2, 38}, {"Ruby Ring", "international", 0, 0}} {
		got, err := localImpact(context.Background(), db, tc.host, "A", "Rings", tc.base, "rare", 81, []string{id, "explicit.stat_99"})
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Ratio != tc.ratio || got[0].Samples != tc.n || got[1].Samples != 0 || (tc.n > 0 && got[0].Label != "key") {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
}
