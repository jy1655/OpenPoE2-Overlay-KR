package overlay

import (
	"testing"

	glossary "poe2filter/docs/ko"
)

// A magic item copied from the Korean client prints one line, affix names
// around the base. With a 1.0 base the Korean table lacked, the whole line
// went to the Kakao trade site as the base type, which answered "Unknown
// item base type".
func TestKoreanMagicItemOfANewBaseFindsItsBase(t *testing.T) {
	for local, want := range map[string]string{
		"경화가죽 외투": "Hardleather Coat",
		"다홍색 펜던트": "Scarlet Pendant",
		"폭풍 단검":   "",
	} {
		item, err := ParseItem("아이템 종류: 갑옷\n아이템 희귀도: 마법\n튼튼한 "+local+" - 북극곰\n--------\n아이템 레벨: 80", Catalog{})
		if err != nil {
			t.Fatalf("%s: %v", local, err)
		}
		// The search sends the name back in Korean.
		if sent := KakaoSearchName(item.BaseType); sent != local {
			t.Errorf("%s: base %q, searched as %q", local, item.BaseType, sent)
		}
		if want != "" && item.BaseType != want {
			t.Errorf("%s: base %q, want %q", local, item.BaseType, want)
		}
	}
}

// Every base the two trade sites pair is found inside a magic item's name
// and goes back to the Korean site under the same name: a shorter base
// inside it ("룬벼림 질주자 조끼" read as "질주자 조끼") is another item.
func TestKoreanTradeBasesRoundTrip(t *testing.T) {
	l := LocaleByLang("ko")
	bases := 0
	for en, e := range glossary.Load().Items {
		if e.Kind != "base" || e.Group == "gem" {
			continue
		}
		bases++
		found, ok := l.baseIn("튼튼한 " + e.KO + " - 북극곰")
		if !ok || KakaoSearchName(found.en) != e.KO {
			t.Errorf("%s (%s): read as %q, searched as %q", e.KO, en, found.en, KakaoSearchName(found.en))
		}
	}
	// The armour and weapon lists alone hold over 1,600 bases; a glossary
	// that left a category out would pass with nothing to check.
	if bases < 2000 {
		t.Errorf("only %d bases in the glossary", bases)
	}
}

// A name only the trade sites pair is learnt with the kind of the base it is
// a variant of, and the longest base wins.
func TestAddTradeNames(t *testing.T) {
	l := newLocale(localeFile{Lang: "ko", Texts: map[string][2]string{"RARITY": {"Rarity", "아이템 희귀도"}}})
	l.items["비호 버클러"] = localName{"Aegis Buckler", "Buckler"}
	l.itemNames["비호 버클러"] = "비호 버클러"
	l.itemsByLength = append(l.itemsByLength, "비호 버클러")
	l.itemByEnglish["Aegis Buckler"] = "비호 버클러"
	l.addTradeNames(map[string]glossary.Entry{
		"Runeforged Aegis Buckler": {KO: "룬벼림 비호 버클러", Group: "armour", Kind: "base"},
		"Aegis Buckler":            {KO: "다른 표기", Group: "armour", Kind: "base"},
		"Vow of Naoma":             {KO: "나오마의 맹세", Group: "armour", Kind: "unique"},
		"Cyclone":                  {KO: "회오리바람", Group: "gem", Kind: "base"},
	})
	if got, ok := l.baseIn("튼튼한 룬벼림 비호 버클러 - 북극곰"); !ok || got.en != "Runeforged Aegis Buckler" || got.category != "Buckler" {
		t.Errorf("magic name read as %+v", got)
	}
	if l.ItemDisplayName("Aegis Buckler") != "비호 버클러" {
		t.Errorf("the table's own name was replaced by %q", l.ItemDisplayName("Aegis Buckler"))
	}
	if u, ok := l.uniques["나오마의 맹세"]; !ok || u.en != "Vow of Naoma" {
		t.Errorf("unique not learnt: %+v", u)
	}
	if _, ok := l.items["회오리바람"]; ok {
		t.Error("a gem was added to the item names")
	}
}
