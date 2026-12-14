package collector

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"poe2filter/internal/prices"
)

// canned answers requests from a function instead of the network.
type canned func(*http.Request) string

func (f canned) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(f(r))),
		Request:    r,
	}, nil
}

func TestGroundBaseExcludesCraftedVariants(t *testing.T) {
	tests := map[string]string{
		"Tense Crossbow":                "Tense Crossbow",
		`"Tense Crossbow"`:              "Tense Crossbow",
		"Runeforged Tense Crossbow":     "",
		"Runemastered Tense Crossbow":   "",
		`"Runemastered Tense Crossbow"`: "",
	}
	for input, want := range tests {
		if got := GroundBase(input); got != want {
			t.Errorf("GroundBase(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNinjaIconReachesTheSnapshot(t *testing.T) {
	var data ninjaResponse
	raw := `{"core":{"rates":{}},"lines":[{"name":"Pragmatism","baseType":"Explorer Armour","primaryValue":2,"listingCount":5,"icon":"https://web.poecdn.com/x/Pragmatism.png"}]}`
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	line := data.Lines[0]
	res := NinjaResult{Uniques: map[string][]NinjaUnique{line.BaseType: {{Name: line.Name, Value: line.PrimaryValue, Unit: data.Core.unit(), Listings: line.ListingCount, Icon: line.Icon}}}}
	got := res.ToExalted(prices.Rates{DivineEx: 100})["Explorer Armour"]
	if len(got) != 1 || got[0].Icon != "https://web.poecdn.com/x/Pragmatism.png" || got[0].ValueEx != 200 {
		t.Fatalf("uniques = %+v", got)
	}
}

// poe.ninja names the currency its values are in and gives its rates per one
// unit of that currency.
func TestNinjaCoreRates(t *testing.T) {
	tests := []struct {
		name, raw, unit string
		divine, chaos   float64
	}{
		{"unnamed", `{"rates":{"exalted":400,"chaos":50}}`, "divine", 400, 8},
		{"divine", `{"primary":"divine","rates":{"exalted":400,"chaos":50}}`, "divine", 400, 8},
		{"exalted", `{"primary":"exalted","rates":{"divine":0.04,"chaos":0.5}}`, "exalted", 25, 2},
		{"chaos", `{"primary":"chaos","rates":{"divine":0.02,"exalted":0.5}}`, "chaos", 25, 0.5},
		{"exalted without rates", `{"primary":"exalted","rates":{}}`, "exalted", 0, 0},
	}
	for _, tc := range tests {
		var c ninjaCore
		if err := json.Unmarshal([]byte(tc.raw), &c); err != nil {
			t.Fatal(err)
		}
		r := c.exRates()
		if c.unit() != tc.unit || !near(r.DivineEx, tc.divine) || !near(r.ChaosEx, tc.chaos) {
			t.Errorf("%s: unit %q, rates %+v; want %q, %v and %v", tc.name, c.unit(), r, tc.unit, tc.divine, tc.chaos)
		}
	}
}

// A unique listed for 30 Exalted Orbs is worth 30, whatever a Divine Orb costs.
func TestNinjaUniquesInExalted(t *testing.T) {
	c := &http.Client{Transport: canned(func(r *http.Request) string {
		if r.URL.Query().Get("type") != "UniqueWeapons" {
			return `{"core":{"rates":{},"primary":"exalted"},"lines":[]}`
		}
		return `{"core":{"items":[{"id":"exalted"}],"rates":{},"primary":"exalted","secondary":"divine"},
			"lines":[{"name":"Skysliver","baseType":"Winged Spear","primaryValue":30,"listingCount":1}]}`
	})}
	res := FetchNinjaUniques(context.Background(), c, "Any League")
	if len(res.Failed) != len(NinjaUniqueTypes)-1 {
		t.Fatalf("failed: %v", res.Failed)
	}
	if res.DivineEx != 0 {
		t.Errorf("an overview without rates reported one: %v", res.DivineEx)
	}
	got := res.ToExalted(prices.Rates{DivineEx: 24})["Winged Spear"]
	if len(got) != 1 || got[0].Name != "Skysliver" || got[0].ValueEx != 30 {
		t.Fatalf("uniques = %+v, want Skysliver at 30 ex", got)
	}
}

func TestNinjaValuesFollowTheirUnit(t *testing.T) {
	res := NinjaResult{Uniques: map[string][]NinjaUnique{"Winged Spear": {
		{Name: "exalted", Value: 30, Unit: "exalted"},
		{Name: "divine", Value: 30, Unit: "divine"},
		{Name: "chaos", Value: 30, Unit: "chaos"},
		{Name: "unknown", Value: 30, Unit: "mirror"},
	}}}
	want := map[string]float64{"exalted": 30, "divine": 720, "chaos": 60}
	got := res.ToExalted(prices.Rates{DivineEx: 24, ChaosEx: 2})["Winged Spear"]
	if len(got) != len(want) {
		t.Fatalf("uniques = %+v", got)
	}
	for _, u := range got {
		if u.ValueEx != want[u.Name] {
			t.Errorf("%s = %v ex, want %v", u.Name, u.ValueEx, want[u.Name])
		}
	}
}
