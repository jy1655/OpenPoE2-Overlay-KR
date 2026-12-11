package overlay

import (
	"strings"
	"testing"
)

// Turkish has no trade site edition: its table words the modifiers itself.
// The item below is written with the game's own Turkish strings.
func turkishCatalog() Catalog {
	return Catalog{UpdatedAtMs: 7, Stats: []StatGroup{
		{ID: "explicit", Label: "Explicit", Entries: []StatEntry{
			{ID: "explicit.stat_3299347043", Text: "# to maximum Life", Type: "explicit"},
			{ID: "explicit.stat_3372524247", Text: "#% to Fire Resistance", Type: "explicit"},
			{ID: "explicit.stat_1940865751", Text: "Adds # to # Physical Damage", Type: "explicit"},
		}},
		{ID: "crafted", Label: "Crafted", Entries: []StatEntry{
			{ID: "crafted.stat_3372524247", Text: "#% to Fire Resistance", Type: "crafted"},
		}},
	}}
}

const turkishHelmet = `Eşya Sınıfı: Miğferler
Nadirlik: Nadir
Doom Crown
Tüylü Şapka
--------
Gerektirdiği: Seviye 65, 110 Çvk
--------
Eşya Seviyesi: 81
--------
{ Ön Ek Değiştirici "a" (Kademe: 1) }
Maksimum cana +142
{ Üretilmiş Son Ek Değiştirici "b" (Kademe: 2) }
Ateş Direncine %+39
{ Ön Ek Değiştirici "c" (Kademe: 3) }
Adds 10 to 20 Physical Damage
--------
Bozulmuş`

func TestTurkishTable(t *testing.T) {
	l := LocaleByLang("tr")
	if l == nil {
		t.Fatal("no Turkish table")
	}
	if !l.HasOwnStats() || TradeHostFor("tr") != "" || OCRTagFor("tr") != "tr-TR" {
		t.Errorf("own stats %v, trade host %q, OCR %q", l.HasOwnStats(), TradeHostFor("tr"), OCRTagFor("tr"))
	}
	if got := DetectLocale(turkishHelmet); got != l {
		t.Errorf("the item was not taken for Turkish: %v", got)
	}
	// Both forms of a name ("Altın Kolye", "Altın Kolyesi") name the base.
	for local, want := range map[string]string{"Altın Kolye": "Gold Amulet", "altın kolyesi": "Gold Amulet", "Tüylü Şapka": "Plumed Cap"} {
		if n, ok := l.item(local); !ok || n.en != want {
			t.Errorf("%s -> %q, want %s", local, n.en, want)
		}
	}
	if en, ok := l.EnglishName("Ateş Topu"); !ok || en != "Fireball" {
		t.Errorf("Ateş Topu -> %q", en)
	}
	if u := l.uniques["kelle avcısı"]; u.en != "Headhunter" {
		t.Errorf("Kelle Avcısı -> %q", u.en)
	}
	for key, re := range l.patterns {
		if re == nil {
			t.Errorf("pattern %s did not compile", key)
		}
	}
	if len(l.patterns) != 7 {
		t.Errorf("%d patterns, want 7", len(l.patterns))
	}
	own := l.OwnCatalog(turkishCatalog())
	if got := own.Stats[0].Entries[0]; got.ID != "explicit.stat_3299347043" || got.Text != "Maksimum cana #" {
		t.Errorf("own catalog: %+v", got)
	}
	// A stat the game has no Turkish for keeps its English wording.
	if got := own.Stats[0].Entries[2].Text; got != "Adds # to # Physical Damage" {
		t.Errorf("own catalog: %q", got)
	}
}

func TestTurkishRareItem(t *testing.T) {
	english := turkishCatalog()
	l := LocaleByLang("tr")
	if l == nil {
		t.Fatal("no Turkish table")
	}
	check := func(t *testing.T) {
		item, err := ParseItem(turkishHelmet, english)
		if err != nil {
			t.Fatal(err)
		}
		mods := ownMods(item.Mods)
		if item.Lang != "tr" || item.BaseType != "Plumed Cap" || item.Class != "Helmets" || item.ItemLevel != 81 ||
			item.RequiredLevel != 65 || !item.Corrupted || len(mods) != 3 ||
			mods[0].StatID != "explicit.stat_3299347043" || mods[0].Tier != 1 || mods[0].Affix != "prefix" ||
			mods[1].StatID != "crafted.stat_3372524247" || mods[1].Tier != 2 || mods[1].Affix != "suffix" ||
			mods[2].StatID != "explicit.stat_1940865751" {
			t.Errorf("read %q %q %q ilvl %d req %d corrupted %v\nmods %+v", item.Lang, item.BaseType, item.Class,
				item.ItemLevel, item.RequiredLevel, item.Corrupted, mods)
		}
		if len(mods) > 0 && (len(mods[0].Values) != 1 || mods[0].Values[0] != 142) {
			t.Errorf("life %+v", mods[0].Values)
		}
	}
	// As the app runs it: the table's wording laid over the English catalog.
	t.Run("own catalog", func(t *testing.T) {
		LocaleCatalog = func(string) (Catalog, error) { return l.OwnCatalog(english), nil }
		defer func() { LocaleCatalog = nil }()
		check(t)
	})
	// With no catalog in the language at all the table's pairs still carry
	// every line into English.
	t.Run("table only", func(t *testing.T) {
		LocaleCatalog = func(string) (Catalog, error) { return Catalog{}, nil }
		defer func() { LocaleCatalog = nil }()
		check(t)
	})
}

func TestTurkishLinesBecomeEnglish(t *testing.T) {
	l := LocaleByLang("tr")
	if l == nil {
		t.Fatal("no Turkish table")
	}
	for local, want := range map[string]string{
		"Maksimum cana +85":         "+85 to maximum Life",
		"%15 hareket hızı artışı":   "15% increased Movement Speed",
		"Saldırı hızında %12 artış": "12% increased Attack Speed",
		"Ateş Direncine %+30":       "+30% to Fire Resistance",
		"Ruha +40":                  "+40 to Spirit",
		"Maksimum cana +85(80-89)":  "+85(80-89) to maximum Life",
		// A variant the game has no Turkish for is its English text with a
		// full stop.
		"10% reduced Movement Speed.":  "10% reduced Movement Speed",
		"8% reduced Attack Speed.":     "8% reduced Attack Speed",
		"Something the table lacks 5%": "",
	} {
		got, ok := l.englishLine(local, nil, nil)
		if want == "" {
			if ok {
				t.Errorf("%q became %q", local, got)
			}
			continue
		}
		if !ok || !strings.EqualFold(got, want) {
			t.Errorf("%q -> %q (%v), want %q", local, got, ok, want)
		}
	}
}
