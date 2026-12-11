package overlay

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPackLanguageTableAddsAGameLanguage(t *testing.T) {
	t.Cleanup(func() { UseLocaleFiles(nil) })
	tr := map[string]any{
		"lang": "pl", "built": "2026-12-11", "trade_host": "pl.example.org", "ocr_tag": "pl-PL",
		"texts": map[string][2]string{"ITEM_CLASS": {"Item Class: ", "Klasa przedmiotu: "}, "RARITY": {"Rarity: ", "Rzadkość: "},
			"RARITY_RARE": {"Rare", "Nadir"}},
		"patterns": map[string][2]string{},
	}
	raw, _ := json.Marshal(tr)
	if DetectLocale("Klasa przedmiotu: Hełmy\nRzadkość: Rzadki\n") != nil {
		t.Fatal("Polish known before its table came")
	}
	used, err := UseLocaleFiles([][]byte{raw})
	if err != nil || len(used) != 1 || used[0] != "pl" {
		t.Fatalf("used %v, %v", used, err)
	}
	if l := DetectLocale("Klasa przedmiotu: Hełmy\nRzadkość: Rzadki\n"); l == nil || l.Lang != "pl" {
		t.Fatalf("Polish item text not recognised: %v", l)
	}
	if TradeHostFor("pl") != "pl.example.org" || OCRTagFor("pl") != "pl-PL" {
		t.Errorf("table's site and recognizer language: %q %q", TradeHostFor("pl"), OCRTagFor("pl"))
	}
	if LocaleByLang("de") == nil || TradeHostFor("de") != "de.pathofexile.com" {
		t.Error("the built-in languages must stay")
	}
	UseLocaleFiles(nil)
	if LocaleByLang("pl") != nil {
		t.Error("Polish still there after the pack went away")
	}
}

func TestPackLanguageTableReplacesOnlyWhenNewer(t *testing.T) {
	t.Cleanup(func() { UseLocaleFiles(nil) })
	builtIn := embeddedLocaleFiles()["de"]
	old := builtIn
	old.Texts = map[string][2]string{"ITEM_CLASS": {"Item Class: ", "ALTE KLASSE: "}}
	raw, _ := json.Marshal(old)
	if used, _ := UseLocaleFiles([][]byte{raw}); len(used) != 0 {
		t.Errorf("a table as old as the built-in one was used: %v", used)
	}
	newer := old
	newer.Built = "2030-01-01"
	raw, _ = json.Marshal(newer)
	if used, _ := UseLocaleFiles([][]byte{raw}); len(used) != 1 {
		t.Fatalf("a newer table was not used: %v", used)
	}
	if l := DetectLocale("ALTE KLASSE: Helme\n"); l == nil || l.Lang != "de" {
		t.Error("the newer German table is not in use")
	}
	if _, err := UseLocaleFiles([][]byte{[]byte(`{"lang":"xx"}`)}); err == nil {
		t.Error("a table without texts was accepted")
	}
}

func TestPackRuneshapeReplacesOnlyWhenNewer(t *testing.T) {
	t.Cleanup(func() { UseRuneshape(nil) })
	builtIn := len(runeRecipes())
	if used, _ := UseRuneshape([]byte(`{"built":"2000-01-01","recipes":[{"reward":"Old","count":1,"tier":"Lv1+","runes":["a"]}]}`)); used {
		t.Error("an older table was used")
	}
	used, err := UseRuneshape([]byte(`{"built":"2030-01-01","recipes":[{"reward":"New Reward","count":2,"tier":"Lv1+","runes":["a","b"]}]}`))
	if err != nil || !used || len(runeRecipes()) != 1 || runeRecipes()[0].Reward != "New Reward" {
		t.Fatalf("newer table: used %v, %v, %d recipes", used, err, len(runeRecipes()))
	}
	if _, err := UseRuneshape([]byte(`{"built":"2030-01-01","recipes":[]}`)); err == nil || len(runeRecipes()) != builtIn {
		t.Errorf("an empty table must be refused and the built-in one used: %v", err)
	}
	if !strings.Contains(string(runeshapeJSON), `"built"`) {
		t.Error("the built-in table must carry its build time")
	}
}

// The fork's signed data pack may bring a Runeshape table newer than the
// embedded one: a game-data pack's table must be newer than that one.
func TestPackRuneshapeMustBeNewerThanTheSignedDataPacks(t *testing.T) {
	t.Cleanup(func() { UseRuneshape(nil) })
	saved := runeshapeBuiltIn
	t.Cleanup(func() { runeshapeBuiltIn = saved })
	runeshapeBuiltIn = func() []byte {
		return []byte(`{"built":"2031-01-01","recipes":[{"reward":"Signed","count":1,"tier":"Lv1+","runes":["a"]}]}`)
	}
	if used, _ := UseRuneshape([]byte(`{"built":"2030-01-01","recipes":[{"reward":"Pack","count":1,"tier":"Lv1+","runes":["a"]}]}`)); used {
		t.Error("a pack table older than the signed data pack's was used")
	}
	if used, _ := UseRuneshape([]byte(`{"built":"2032-01-01","recipes":[{"reward":"Pack","count":1,"tier":"Lv1+","runes":["a"]}]}`)); !used {
		t.Error("a pack table newer than the signed data pack's was not used")
	}
}

// The Korean table stays the fork's own, however new a pack's is.
func TestAPacksKoreanTableIsNotUsed(t *testing.T) {
	t.Cleanup(func() { UseLocaleFiles(nil) })
	before := LocaleByLang("ko").ItemDisplayName("Iron Ring")
	raw := []byte(`{"lang":"ko","built":"2099-01-01","texts":{"RARITY":["Rarity","x"]},"names":{"item":[["다른 이름","Iron Ring","Ring"]]}}`)
	used, err := UseLocaleFiles([][]byte{raw})
	if err != nil || len(used) != 0 {
		t.Fatalf("used %v, %v", used, err)
	}
	if got := LocaleByLang("ko").ItemDisplayName("Iron Ring"); got != before || got == "다른 이름" {
		t.Errorf("Iron Ring is %q, was %q", got, before)
	}
}
