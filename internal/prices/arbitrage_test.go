package prices

import (
	"math"
	"testing"
)

func TestCycles(t *testing.T) {
	list := []CurrencyPrice{
		// Bought for 10 Ex on the Exalted market, sold for 0.1 Divine that
		// is worth 12 Ex: +20%.
		{Name: "Orb of Annulment", Markets: []MarketPrice{{Base: "exalted", ValueEx: 10, Units: 50}, {Base: "divine", ValueEx: 12, Units: 8}}},
		// +5%: below the threshold.
		{Name: "Regal Orb", Markets: []MarketPrice{{Base: "exalted", ValueEx: 2, Units: 100}, {Base: "chaos", ValueEx: 2.1, Units: 100}}},
		// The dearer market saw too few trades.
		{Name: "Vaal Orb", Markets: []MarketPrice{{Base: "exalted", ValueEx: 1, Units: 100}, {Base: "divine", ValueEx: 3, Units: 1}}},
		// One market only, or a market without a price.
		{Name: "Mirror", Markets: []MarketPrice{{Base: "divine", ValueEx: 99999, Units: 1}}},
		{Name: "Broken", Markets: []MarketPrice{{Base: "exalted", ValueEx: 0, Units: 10}, {Base: "chaos", ValueEx: 5, Units: 10}}},
		// Bought for 150 Ex, sold for Chaos worth 187.5 Ex: +25%, listed first.
		{Name: "Divine Orb", Markets: []MarketPrice{{Base: "exalted", ValueEx: 150, Units: 500}, {Base: "chaos", ValueEx: 187.5, Units: 40}}},
	}
	got := Cycles(list, 0.1, 5)
	if len(got) != 2 {
		t.Fatalf("cycles = %+v", got)
	}
	if got[0].Item != "Divine Orb" || got[0].From != "exalted" || got[0].Via != "chaos" || math.Abs(got[0].Gain-0.25) > 1e-9 || got[0].Units != 40 {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Item != "Orb of Annulment" || got[1].From != "exalted" || got[1].Via != "divine" || math.Abs(got[1].Gain-0.2) > 1e-9 || got[1].Units != 8 {
		t.Fatalf("second = %+v", got[1])
	}
	if len(Cycles(list, 0.5, 5)) != 0 {
		t.Fatal("a 50% threshold still found rounds")
	}
	if n := len(Cycles(list, 0, 0)); n != 4 {
		t.Fatalf("without limits: %d rounds, want 4", n)
	}
}
