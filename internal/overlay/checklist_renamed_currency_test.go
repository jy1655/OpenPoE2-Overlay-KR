package overlay

import (
	"testing"

	"poe2filter/internal/filter"
	"poe2filter/internal/prices"
)

// The three currencies patch 1.0.0c renamed, copied from the Korean client
// under the game's new name or the old one, reach their price, also from a
// price list that still carries the old English names (the app reads its
// stored prices through AdaptPrices, as here).
func TestRenamedCurrencyCopiedInKoreanGetsItsPrice(t *testing.T) {
	stored := &prices.Snapshot{
		Rates: prices.Rates{DivineEx: 400, ChaosEx: 8},
		Currency: []prices.CurrencyPrice{
			{Name: "Crimson Copper", Category: "Currency", ValueEx: 4},
			{Name: "Crimson Leather", Category: "Currency", ValueEx: 6},
			{Name: "Crimson Silver", Category: "Currency", ValueEx: 15},
		},
	}
	snap := filter.BuiltInGameNames().AdaptPrices(stored)
	for _, tc := range []struct {
		names []string
		want  float64
	}{
		{[]string{"혈귀 수지", "진홍 구리"}, 4},
		{[]string{"혈귀 실낱", "진홍 가죽"}, 6},
		{[]string{"혈귀 성유", "진홍 은"}, 15},
	} {
		for _, name := range tc.names {
			item, err := ParseItem("아이템 종류: 중첩 가능 화폐\n아이템 희귀도: 화폐\n"+name+"\n--------\n중첩 개수: 3/20", Catalog{})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if item.Rarity != "currency" || item.StackSize != 3 {
				t.Errorf("%s: rarity %q, stack %d; the price window quotes only currency or stacks", name, item.Rarity, item.StackSize)
			}
			// The price window asks for the base type's quote (OverlayApp.svelte loadQuote).
			q := QuoteCurrency(snap, item.BaseType)
			if !q.Found || q.ValueEx != tc.want || q.DivineEx != 400 {
				t.Errorf("%s (%q): quote %+v, want %g ex", name, item.BaseType, q, tc.want)
			}
		}
	}
}
