package app

import (
	"context"
	"testing"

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

	names := []string{"Divine Orb"}
	for en := range gameNamesKO {
		names = append(names, en)
	}
	for i := 0; i < 20; i++ { // map order once decided which name won
		local := koreanNames(names)
		for en, want := range gameNamesKO {
			if local[en] != want {
				t.Fatalf("economy: %s is %q, want %q", en, local[en], want)
			}
		}
		if local["Divine Orb"] != "신성한 오브" {
			t.Fatalf("economy: Divine Orb is %q", local["Divine Orb"])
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
	s := newAppService(Meta{DataDir: t.TempDir()})
	for name, rename := range map[string]func(string) string{"searches": s.overlayClient.CurrentName, "lists": s.overlayCatalog.Rename} {
		if rename == nil || rename("Crimson Silver") != "Sanguar Oil" || rename("Exalted Orb") != "Exalted Orb" {
			t.Errorf("%s do not bring renamed currencies up to date", name)
		}
	}
}
