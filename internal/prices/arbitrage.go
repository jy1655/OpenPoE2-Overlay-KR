package prices

import (
	"math"
	"sort"
)

// Arbitrage hints from the Currency Exchange: an item whose markets against
// two currencies disagree can be bought with one and sold for the other,
// and that currency changed back to the first. The idea is Arbiter's
// (https://github.com/Shazambom/Arbiter, MIT); the maths here run on this
// app's price snapshot.
//
// Each market's ValueEx is already one item's price in Exalted Orbs at the
// snapshot's rates, so going A → item → B → A returns
//
//	ValueEx(item, B) / ValueEx(item, A)
//
// of what was put in. The figures are averages of completed trades over
// hours, not the order book: the hint says where to look, not what a trade
// will give.

// Cycle is one round A → Item → B → A.
type Cycle struct {
	Item string `json:"item"`
	// From is the currency spent and got back, Via the one the item is sold
	// for ("exalted", "chaos", "divine").
	From string `json:"from"`
	Via  string `json:"via"`
	// BuyEx and SellEx are one item's price on the two markets, in Exalted.
	BuyEx  float64 `json:"buyEx"`
	SellEx float64 `json:"sellEx"`
	// Gain is the return less one (0.12: 12% more than put in).
	Gain float64 `json:"gain"`
	// Units is the smaller of the two markets' traded units.
	Units float64 `json:"units"`
}

// MaxCycles is how many hints Cycles returns at most.
const MaxCycles = 20

// Cycles lists the rounds that return more than 1+minGain, on markets that
// each saw at least minUnits traded, best first.
func Cycles(list []CurrencyPrice, minGain, minUnits float64) []Cycle {
	var out []Cycle
	for _, c := range list {
		for _, a := range c.Markets {
			if a.ValueEx <= 0 || a.Units < minUnits {
				continue
			}
			for _, b := range c.Markets {
				if b.Base == a.Base || b.ValueEx <= 0 || b.Units < minUnits {
					continue
				}
				gain := b.ValueEx/a.ValueEx - 1
				if gain <= minGain || math.IsInf(gain, 0) || math.IsNaN(gain) {
					continue
				}
				out = append(out, Cycle{Item: c.Name, From: a.Base, Via: b.Base, BuyEx: a.ValueEx, SellEx: b.ValueEx,
					Gain: gain, Units: math.Min(a.Units, b.Units)})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Gain != out[j].Gain {
			return out[i].Gain > out[j].Gain
		}
		return out[i].Item < out[j].Item
	})
	if len(out) > MaxCycles {
		out = out[:MaxCycles]
	}
	return out
}
