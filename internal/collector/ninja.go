package collector

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"poe2filter/internal/prices"
)

const ninjaOverviewURL = "https://poe.ninja/poe2/api/economy/stash/current/item/overview"

// NinjaUniqueTypes are the poe.ninja overview types that contain uniques.
var NinjaUniqueTypes = []string{
	"UniqueArmours",
	"UniqueWeapons",
	"UniqueAccessories",
	"UniqueFlasks",
	"UniqueCharms",
	"UniqueJewels",
	"UniqueSanctumRelics",
	"UniqueTablets",
}

// The currencies poe.ninja prices a league in.
const (
	ninjaDivine  = "divine"
	ninjaExalted = "exalted"
	ninjaChaos   = "chaos"
)

// ninjaCore names the currency an overview's values are in. It is not always
// the Divine Orb: a league that has just started is priced in Exalted Orbs.
type ninjaCore struct {
	Primary string             `json:"primary"`
	Rates   map[string]float64 `json:"rates"` // units per 1 of the primary
}

// unit is the currency the values are in. An overview that does not name one
// is in Divine Orbs.
func (c ninjaCore) unit() string {
	if c.Primary == "" {
		return ninjaDivine
	}
	return c.Primary
}

// per returns how many of a currency one unit of the primary buys.
func (c ninjaCore) per(id string) float64 {
	if id == c.unit() {
		return 1
	}
	return c.Rates[id]
}

// exRates returns the Divine and Chaos Orb rates in Exalted Orbs, zero for
// what the overview does not carry.
func (c ninjaCore) exRates() prices.Rates {
	var r prices.Rates
	ex := c.per(ninjaExalted)
	if ex <= 0 {
		return r
	}
	if d := c.per(ninjaDivine); d > 0 {
		r.DivineEx = ex / d
	}
	if ch := c.per(ninjaChaos); ch > 0 {
		r.ChaosEx = ex / ch
	}
	return r
}

// ninjaEx converts a poe.ninja value to Exalted Orbs. It reports false when
// the rates do not cover the value's currency.
func ninjaEx(value float64, unit string, r prices.Rates) (float64, bool) {
	switch unit {
	case ninjaExalted:
		return value, true
	case ninjaDivine, "":
		return value * r.DivineEx, r.DivineEx > 0
	case ninjaChaos:
		return value * r.ChaosEx, r.ChaosEx > 0
	}
	return 0, false
}

type ninjaResponse struct {
	Core  ninjaCore `json:"core"`
	Lines []struct {
		Name         string  `json:"name"`
		BaseType     string  `json:"baseType"`
		PrimaryValue float64 `json:"primaryValue"` // in the core's currency
		ListingCount int     `json:"listingCount"`
		Icon         string  `json:"icon"`
	} `json:"lines"`
}

// NinjaResult holds the uniques fetched from poe.ninja.
type NinjaResult struct {
	// Uniques lists every unique keyed by its ground base type. Values are in
	// the currency poe.ninja reported; ToExalted converts them once the final
	// rates are known.
	Uniques map[string][]NinjaUnique
	// DivineEx and ChaosEx are exchange rates (0 when not reported).
	DivineEx float64
	ChaosEx  float64
	// Failed lists overview types that could not be fetched.
	Failed map[string]error
}

// NinjaUnique is a unique price as reported by poe.ninja.
type NinjaUnique struct {
	Name     string
	Category string
	Value    float64
	Unit     string // currency of Value: divine, exalted or chaos
	Listings int
	Icon     string
}

// GroundBase returns the directly droppable base represented by a poe.ninja
// row. Runeforged and Runemastered bases are crafted variants: folding their
// prices into the plain base makes a cheap ground drop look valuable.
// Returning an empty string excludes those rows before aggregation.
func GroundBase(base string) string {
	b := strings.TrimSpace(strings.ReplaceAll(base, "\"", ""))
	if strings.HasPrefix(b, "Runeforged ") || strings.HasPrefix(b, "Runemastered ") {
		return ""
	}
	return b
}

// FetchNinjaUniques fetches all unique categories concurrently. Categories that
// fail are reported in Failed instead of silently disappearing.
func FetchNinjaUniques(ctx context.Context, c *http.Client, league string) NinjaResult {
	res := NinjaResult{
		Uniques: make(map[string][]NinjaUnique),
		Failed:  make(map[string]error),
	}
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, typ := range NinjaUniqueTypes {
		wg.Add(1)
		go func(typ string) {
			defer wg.Done()
			u := fmt.Sprintf("%s?league=%s&type=%s", ninjaOverviewURL, url.QueryEscape(league), url.QueryEscape(typ))
			var data ninjaResponse
			err := getJSON(ctx, c, u, &data)

			mu.Lock()
			defer mu.Unlock()
			if err == nil && len(data.Lines) == 0 {
				err = fmt.Errorf("empty response")
			}
			if err != nil {
				res.Failed[typ] = err
				return
			}
			if r := data.Core.exRates(); r.DivineEx > 0 {
				res.DivineEx = r.DivineEx
				if r.ChaosEx > 0 {
					res.ChaosEx = r.ChaosEx
				}
			}
			for _, line := range data.Lines {
				base := GroundBase(line.BaseType)
				if base == "" || line.Name == "" {
					continue
				}
				res.Uniques[base] = append(res.Uniques[base], NinjaUnique{
					Name:     line.Name,
					Category: typ,
					Value:    line.PrimaryValue,
					Unit:     data.Core.unit(),
					Listings: line.ListingCount,
					Icon:     line.Icon,
				})
			}
		}(typ)
	}
	wg.Wait()
	return res
}

// ToExalted converts poe.ninja uniques into snapshot uniques. A unique priced
// in a currency the rates do not cover is left out.
func (r NinjaResult) ToExalted(rates prices.Rates) map[string][]prices.Unique {
	out := make(map[string][]prices.Unique, len(r.Uniques))
	for base, list := range r.Uniques {
		for _, u := range list {
			ex, ok := ninjaEx(u.Value, u.Unit, rates)
			if !ok {
				continue
			}
			out[base] = append(out[base], prices.Unique{
				Name:     u.Name,
				Category: u.Category,
				ValueEx:  ex,
				Listings: u.Listings,
				Icon:     u.Icon,
			})
		}
	}
	return out
}

// AggregateUniqueBases turns per-base unique lists into UniqueBase entries.
func AggregateUniqueBases(uniques map[string][]prices.Unique) map[string]prices.UniqueBase {
	out := make(map[string]prices.UniqueBase, len(uniques))
	for base, list := range uniques {
		var ub prices.UniqueBase
		for _, u := range list {
			if u.ValueEx >= ub.MaxEx {
				ub.MaxEx = u.ValueEx
				ub.TopName = u.Name
			}
		}
		ub.Uniques = list
		out[base] = ub
	}
	return out
}
