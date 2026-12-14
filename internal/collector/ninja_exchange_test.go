package collector

import (
	"context"
	"net/http"
	"testing"

	"poe2filter/internal/prices"
)

// poe2scout is the source the thresholds were tuned against, so the merge may
// only fill holes. Overwriting a price here would quietly move every rule that
// depends on it.
func TestMergeExchangeOnlyFillsHoles(t *testing.T) {
	have := []prices.CurrencyPrice{
		{Name: "Chaos Orb", Category: "currency", ValueEx: 10},
		{Name: "Arakaali's Lust", Category: "lineagesupportgems", ValueEx: 4},
	}
	add := []NinjaExchangePrice{
		{Name: "Chaos Orb", Category: "currency", Value: 1}, // already known
		{Name: "arakaali's lust", Category: "x", Value: 1},  // same name, other case
		{Name: "Helbrym's Hide", Category: "lineagesupportgems", Value: 0.005},
	}
	out := MergeExchangePrices(have, add, prices.Rates{DivineEx: 400})

	if len(out) != 3 {
		t.Fatalf("expected one addition, got %d entries: %+v", len(out), out)
	}
	if out[0].ValueEx != 10 || out[1].ValueEx != 4 {
		t.Error("an existing price must not be touched")
	}
	got := out[2]
	if got.Name != "Helbrym's Hide" || got.Category != "lineagesupportgems" {
		t.Errorf("wrong entry added: %+v", got)
	}
	if want := 0.005 * 400; got.ValueEx != want {
		t.Errorf("divine should be converted to exalted: got %v, want %v", got.ValueEx, want)
	}
}

// Without a rate the divine values cannot be converted, and guessing would be
// worse than leaving the holes open.
func TestMergeExchangeNeedsARate(t *testing.T) {
	have := []prices.CurrencyPrice{{Name: "Chaos Orb", ValueEx: 10}}
	out := MergeExchangePrices(have, []NinjaExchangePrice{{Name: "Helbrym's Hide", Value: 1}}, prices.Rates{})
	if len(out) != 1 {
		t.Errorf("nothing should be added without a divine rate: %+v", out)
	}
}

// A league priced in Exalted Orbs: the values are taken as they are and the
// Divine rate comes out of the core's rates.
func TestNinjaExchangeInExalted(t *testing.T) {
	body := `{"core":{"rates":{"divine":0.04,"chaos":0.5},"primary":"exalted","secondary":"divine"},
		"lines":[{"id":"divine","primaryValue":25,"volumePrimaryValue":250},{"id":"glacial-rune","primaryValue":2,"volumePrimaryValue":1}],
		"items":[{"id":"divine","name":"Divine Orb","category":"Currency"},{"id":"glacial-rune","name":"Glacial Rune","category":"Runes"}]}`
	c := &http.Client{Transport: canned(func(*http.Request) string { return body })}
	got, rates, failed := FetchNinjaExchange(context.Background(), c, "Any League", []string{"Currency"})
	if len(failed) != 0 {
		t.Fatalf("failed: %v", failed)
	}
	if !near(rates.DivineEx, 25) || !near(rates.ChaosEx, 2) {
		t.Errorf("rates = %+v, want 25 and 2", rates)
	}
	out := MergeExchangePrices(nil, got, prices.Rates{DivineEx: 23.6})
	want := map[string]float64{"Divine Orb": 25, "Glacial Rune": 2}
	if len(out) != len(want) {
		t.Fatalf("prices = %+v", out)
	}
	for _, p := range out {
		if p.ValueEx != want[p.Name] {
			t.Errorf("%s = %v ex, want %v", p.Name, p.ValueEx, want[p.Name])
		}
	}
}
