package app

import (
	"context"
	"testing"
	"time"

	"poe2filter/internal/collector"
	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

// The Korean tables read both of a renamed currency's names (the Kakao trade
// site's old one too); what is shown is the game's current name.
var gameNamesKO = map[string]string{"Sanguar Resin": "혈귀 수지", "Sanguar Thread": "혈귀 실낱", "Sanguar Oil": "혈귀 성유"}

type kakaoTrade struct{}

func (kakaoTrade) Edition() edition.Edition    { return edition.Kakao() }
func (kakaoTrade) Host() string                { return "" }
func (kakaoTrade) League() string              { return "Standard" }
func (kakaoTrade) PublicReader() *trade.Client { return nil }

type fixedCatalog overlay.Catalog

func (c fixedCatalog) Load(context.Context) (overlay.Catalog, error) { return overlay.Catalog(c), nil }

func TestShownNamesAreTheGamesCurrentNames(t *testing.T) {
	s := &StashService{stashDependencies: stashDependencies{gameLanguage: func() string { return "ko" }}, overlayClient: kakaoTrade{}}
	view := StashView{}
	for en := range gameNamesKO {
		view.Items = append(view.Items, stashItem{Name: en})
	}
	s.localizeStashItems(&view)
	for _, item := range view.Items {
		if !isGameNameKO(item.Name) {
			t.Errorf("stash card shows %q", item.Name)
		}
	}

	var currencies fixedCatalog
	for en := range gameNamesKO {
		currencies.Currencies = append(currencies.Currencies, overlay.CurrencyEntry{ID: en, Text: en})
	}
	s.overlayCatalog = currencies
	options, err := s.GetStashCurrencies()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range options {
		if o.Name != gameNamesKO[o.ID] {
			t.Errorf("stash currency %s shows %q", o.ID, o.Name)
		}
	}

}

// poe2scout still lists the renamed currencies under their old names, and the
// lists kept on disk have the old Korean ones beside them.
func TestEconomyShowsCurrentNamesOfAnOldList(t *testing.T) {
	s := newEconomyService(t.TempDir(), nil)
	old := []string{"Crimson Copper", "Crimson Leather", "Crimson Silver", "Divine Orb"}
	want := [][2]string{{"Sanguar Resin", "혈귀 수지"}, {"Sanguar Thread", "혈귀 실낱"}, {"Sanguar Oil", "혈귀 성유"}, {"Divine Orb", "신성한 오브"}}
	if _, err := cachedEconomy(s, "Standard", "catalog", func(time.Time) (items []collector.EconomyItem, err error) {
		for _, name := range old {
			items = append(items, collector.EconomyItem{Name: name, Korean: "진홍 은"})
		}
		return items, nil
	}); err != nil {
		t.Fatal(err)
	}
	s.economyNext = time.Time{}
	if _, err := cachedEconomy(s, "Standard", "market-currency", func(time.Time) (snap collector.MarketSnapshot, err error) {
		for _, name := range old {
			snap.Items = append(snap.Items, collector.MarketItem{Name: name, Korean: "진홍 은"})
		}
		return snap, nil
	}); err != nil {
		t.Fatal(err)
	}
	items, err := s.EconomyCatalog("Standard")
	if err != nil || len(items.Data) != len(want) {
		t.Fatal(items, err)
	}
	market, err := s.economyMarket("Standard", "currency")
	if err != nil || len(market.Data.Items) != len(want) {
		t.Fatal(market, err)
	}
	for i, w := range want {
		if it := items.Data[i]; it.Name != w[0] || it.Korean != w[1] {
			t.Errorf("list shows %q %q, want %q", it.Name, it.Korean, w)
		}
		if it := market.Data.Items[i]; it.Name != w[0] || it.Korean != w[1] {
			t.Errorf("market shows %q %q, want %q", it.Name, it.Korean, w)
		}
	}
}

func isGameNameKO(name string) bool {
	for _, ko := range gameNamesKO {
		if name == ko {
			return true
		}
	}
	return false
}

// The app hands the rename table to what asks and reads the trade site.
func TestAppSearchesAndListsCurrentNames(t *testing.T) {
	s := newAppService(Meta{DataDir: appDir(t)})
	for name, rename := range map[string]func(string) string{"searches": s.overlayClient.CurrentName, "lists": s.overlayCatalog.Rename} {
		if rename == nil || rename("Crimson Silver") != "Sanguar Oil" || rename("Exalted Orb") != "Exalted Orb" {
			t.Errorf("%s do not bring renamed currencies up to date", name)
		}
	}
}
