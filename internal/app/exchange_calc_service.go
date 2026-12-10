package app

import (
	"time"

	"poe2filter/internal/prices"
)

// ArbitrageCycle is a round A → item → B → A with the item's Korean name.
type ArbitrageCycle struct {
	prices.Cycle
	Korean string `json:"korean,omitempty"`
}

// ArbitrageView is the economy tab's arbitrage hints: the rounds over
// minGain from the filter's price snapshot, and when it was made.
type ArbitrageView struct {
	Updated time.Time        `json:"updated"`
	League  string           `json:"league"`
	Cycles  []ArbitrageCycle `json:"cycles"`
	// Paired counts the items priced on two or more exchange markets: with
	// none (a snapshot made from other sources) no round can be told.
	Paired int `json:"paired"`
}

// arbitrageMinUnits is how many units each market must have seen for its
// average to stand for a price.
const arbitrageMinUnits = 10

// ExchangeArbitrage lists the Currency Exchange rounds that returned more
// than minGainPct percent at the last price snapshot's averages. Indicative
// only: averages of completed trades, not offers on the book.
func (s *EconomyService) ExchangeArbitrage(minGainPct float64) ArbitrageView {
	v := ArbitrageView{Cycles: []ArbitrageCycle{}}
	snap := s.prices()
	if snap == nil {
		return v
	}
	v.Updated, v.League = snap.GeneratedAt, snap.League
	for _, c := range snap.Currency {
		if len(c.Markets) > 1 {
			v.Paired++
		}
	}
	cycles := prices.Cycles(snap.Currency, max(minGainPct, 0)/100, arbitrageMinUnits)
	names := make([]string, len(cycles))
	for i, c := range cycles {
		names[i] = c.Item
	}
	local := koreanNames(names)
	for _, c := range cycles {
		v.Cycles = append(v.Cycles, ArbitrageCycle{Cycle: c, Korean: local[c.Item]})
	}
	return v
}
