package collector

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"poe2filter/internal/prices"
)

// A patch renamed Crimson Silver to Sanguar Oil: poe2scout still lists the old
// name, poe.ninja already the new one. Both are one item, and poe2scout's
// price and trade id stay first.
func TestCollectBringsNamesUpToDateBeforeMerging(t *testing.T) {
	renames := map[string]string{"Crimson Silver": "Sanguar Oil", "Crimson Leather": "Sanguar Thread"}
	rename := func(name string) string {
		if to := renames[name]; to != "" {
			return to
		}
		return name
	}
	scout := `[{"CategoryApiId":"currency","Text":"Divine Orb","ApiId":"divine","CurrentPrice":100},` +
		`{"CategoryApiId":"currency","Text":"Crimson Silver","ApiId":"crimson-silver","CurrentPrice":15}]`
	client := func(scoutUp bool) *http.Client {
		return &http.Client{Transport: canned(func(r *http.Request) string {
			switch u := r.URL.String(); {
			case strings.HasPrefix(u, ninjaExchangeURL):
				return `{"core":{"primary":"exalted","rates":{"divine":0.01}},` +
					`"items":[{"id":"oil","name":"Sanguar Oil"},{"id":"thread","name":"Sanguar Thread"}],` +
					`"lines":[{"id":"oil","primaryValue":20},{"id":"thread","primaryValue":3}]}`
			case strings.Contains(u, "poe.ninja"):
				return `{"core":{"rates":{}},"lines":[]}`
			case scoutUp:
				return scout
			}
			return "down"
		})}
	}
	check := func(t *testing.T, snap *prices.Snapshot, oil prices.CurrencyPrice) {
		t.Helper()
		got := map[string]prices.CurrencyPrice{}
		for _, c := range snap.Currency {
			if strings.HasPrefix(c.Name, "Crimson") {
				t.Errorf("old name %q", c.Name)
			}
			if _, ok := got[c.Name]; ok {
				t.Errorf("%s twice", c.Name)
			}
			got[c.Name] = c
		}
		if got["Sanguar Oil"].APIID != oil.APIID || got["Sanguar Oil"].ValueEx != oil.ValueEx {
			t.Errorf("Sanguar Oil %+v, want %+v", got["Sanguar Oil"], oil)
		}
		if got["Sanguar Thread"].ValueEx != 3 {
			t.Errorf("Sanguar Thread %+v", got["Sanguar Thread"])
		}
	}

	opt := Options{League: "Test", HTTP: client(true), Rename: rename}
	snap, err := Collect(context.Background(), opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(t, snap, prices.CurrencyPrice{APIID: "crimson-silver", ValueEx: 15})

	// poe2scout down: the previous snapshot's list stands in, and it is
	// brought up to date the same way.
	prev := &prices.Snapshot{League: "Test", Rates: prices.Rates{DivineEx: 100}, Currency: []prices.CurrencyPrice{
		{Name: "Crimson Silver", APIID: "crimson-silver", Category: "currency", ValueEx: 14},
		{Name: "Crimson Leather", APIID: "crimson-leather", Category: "currency", ValueEx: 3}}}
	opt.HTTP = client(false)
	if snap, err = Collect(context.Background(), opt, prev); err != nil {
		t.Fatal(err)
	}
	check(t, snap, prices.CurrencyPrice{APIID: "crimson-silver", ValueEx: 14})
	if prev.Currency[0].Name != "Crimson Silver" {
		t.Error("the previous snapshot was changed in place")
	}
}

func TestCXResultRenamed(t *testing.T) {
	res := CXResult{
		Items: map[string]prices.CurrencyPrice{"Crimson Silver": {Name: "Crimson Silver", ValueEx: 15},
			"Crimson Leather": {Name: "Crimson Leather", ValueEx: 3}, "Sanguar Oil": {Name: "Sanguar Oil", ValueEx: 16}},
		Classes: map[string]string{"Crimson Silver": "StackableCurrency"},
		Weak:    map[string]bool{"Crimson Leather": true},
	}
	got := res.renamed(func(name string) string {
		if to := map[string]string{"Crimson Silver": "Sanguar Oil", "Crimson Leather": "Sanguar Thread"}[name]; to != "" {
			return to
		}
		return name
	})
	if len(got.Items) != 2 || got.Items["Sanguar Oil"].ValueEx != 16 || got.Items["Sanguar Thread"].Name != "Sanguar Thread" ||
		got.Classes["Sanguar Oil"] != "StackableCurrency" || !got.Weak["Sanguar Thread"] {
		t.Errorf("%+v", got)
	}
	if _, ok := res.Items["Crimson Silver"]; !ok {
		t.Error("the result given was changed")
	}
}

// A source that lists an item under both names: the price and how sure it is
// come from the same row, the one under the current name.
func TestRenamedKeepsTheCurrentQuote(t *testing.T) {
	rename := func(name string) string {
		if name == "Crimson Silver" {
			return "Sanguar Oil"
		}
		return name
	}
	res := CXResult{Items: map[string]prices.CurrencyPrice{"Crimson Silver": {ValueEx: 99}, "Sanguar Oil": {ValueEx: 16}},
		Weak: map[string]bool{"Crimson Silver": true}}
	if got := res.renamed(rename); got.Weak["Sanguar Oil"] || got.Items["Sanguar Oil"].ValueEx != 16 {
		t.Errorf("exchange: %+v", got)
	}
	list := renamedExchange([]NinjaExchangePrice{{Name: "Crimson Silver", Value: 99}, {Name: "Sanguar Oil", Value: 16}}, rename)
	if len(list) != 1 || list[0].Value != 16 {
		t.Errorf("poe.ninja: %+v", list)
	}
}
