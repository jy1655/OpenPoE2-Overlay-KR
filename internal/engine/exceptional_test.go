package engine

import (
	"testing"

	"poe2filter/internal/filter"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

// A price for a base of the game that the trade site's list leaves out stays
// and can be named in a rule; a base nobody scans, a low one and a name the
// game no longer has go, and the known bases grow by that one base only.
func TestKeptExceptionalPrices(t *testing.T) {
	names := filter.BuiltInGameNames()
	bases := map[string]string{"plumed cap": "Plumed Cap"}
	all := []prices.ExceptionalPrice{
		{Base: "Plumed Cap"},   // on the site's list, a candidate
		{Base: "Heavy Trap"},   // level 77, not on the site's list
		{Base: "Acrid Wand"},   // level 33: not scanned
		{Base: "Armoured Cap"}, // renamed by 1.0
		{Base: "No Such Base"}, // from a scan of another game version
	}
	// A name NeverSink lists as valuable that the game's table lacks is no base to keep either.
	all = append(all, prices.ExceptionalPrice{Base: "Listed Elsewhere"})
	kept := keptExceptional(all, map[string]bool{"Plumed Cap": true}, trade.Exceptions{Valuable: map[string]bool{"Listed Elsewhere": true}}, names, bases)
	if len(kept) != 2 || kept[0].Base != "Plumed Cap" || kept[1].Base != "Heavy Trap" {
		t.Fatalf("kept %+v", kept)
	}
	if len(bases) != 2 || bases["heavy trap"] != "Heavy Trap" {
		t.Fatalf("known bases %v", bases)
	}
}

// The own-PC scan converts listing prices with its own league's rates only.
func TestScanMarketIsTheScannedLeagues(t *testing.T) {
	own := &prices.Snapshot{League: "Conquerors of Wraeclast"}
	standIn := &prices.Snapshot{League: "Standard"}
	unnamed := &prices.Snapshot{} // does not say whose prices it holds
	if scanMarket(own, " conquerors of wraeclast") != own {
		t.Error("the league's own rates were not used")
	}
	if scanMarket(standIn, "Conquerors of Wraeclast") != nil || scanMarket(unnamed, "Standard") != nil || scanMarket(nil, "Standard") != nil {
		t.Error("rates of another or an unknown league would price the scan")
	}
}
