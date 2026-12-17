package overlay

import (
	"strings"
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

// A name only the trade sites pair is learnt with its kind: the glossary's,
// else that of the base it is a variant of. The longest base wins, the
// table's own names stay, and a unique the table still has under an English
// name the trade site dropped takes the trade site's.
func TestAddTradeNames(t *testing.T) {
	l := newLocale(localeFile{Lang: "ko", Texts: map[string][2]string{"RARITY": {"Rarity", "아이템 희귀도"}}})
	l.items["비호 버클러"] = localName{"Aegis Buckler", "Buckler"}
	l.itemNames["비호 버클러"] = "비호 버클러"
	l.itemsByLength = append(l.itemsByLength, "비호 버클러")
	l.itemByEnglish["Aegis Buckler"] = "비호 버클러"
	l.uniques["비르나바스"] = localName{en: "Brynabas"}
	l.uniques["둘의 이름"] = localName{en: "Old Name"}
	l.addTradeNames(map[string]glossary.Entry{
		"Runeforged Aegis Buckler": {KO: "룬벼림 비호 버클러", Group: "armour", Kind: "base"},
		"Aegis Buckler":            {KO: "다른 표기", Group: "armour", Kind: "base"},
		"Winged Dagger":            {KO: "날개 달린 단검", Group: "weapon", Kind: "base", Category: "Dagger"},
		"Vow of Naoma":             {KO: "나오마의 맹세", Group: "armour", Kind: "unique"},
		"Byrnabas":                 {KO: "비르나바스", Group: "accessory", Kind: "unique"},
		"First Name":               {KO: "둘의 이름", Group: "armour", Kind: "unique"},
		"Second Name":              {KO: "둘의 이름", Group: "armour", Kind: "unique"},
		"Cyclone":                  {KO: "회오리바람", Group: "gem", Kind: "base"},
	})
	if got, ok := l.baseIn("튼튼한 룬벼림 비호 버클러 - 북극곰"); !ok || got.en != "Runeforged Aegis Buckler" || got.category != "Buckler" {
		t.Errorf("magic name read as %+v", got)
	}
	if got, _ := l.item("날개 달린 단검"); itemClass(got) != "Daggers" {
		t.Errorf("a base with the glossary's kind has class %q", itemClass(got))
	}
	if l.ItemDisplayName("Aegis Buckler") != "비호 버클러" {
		t.Errorf("the table's own name was replaced by %q", l.ItemDisplayName("Aegis Buckler"))
	}
	if u, ok := l.uniques["나오마의 맹세"]; !ok || u.en != "Vow of Naoma" {
		t.Errorf("unique not learnt: %+v", u)
	}
	if u := l.uniques["비르나바스"]; u.en != "Byrnabas" {
		t.Errorf("the trade site's spelling was not taken: %q", u.en)
	}
	if u := l.uniques["둘의 이름"]; u.en != "Old Name" {
		t.Errorf("a Korean name with two English names changed to %q", u.en)
	}
	if _, ok := l.items["회오리바람"]; ok {
		t.Error("a gem was added to the item names")
	}
}

// The trade item list on disk can be older than the game: a base the name
// tables resolved must not shrink to a shorter base inside it, which is
// another item.
func TestMagicBaseKeepsABaseTheItemListLacks(t *testing.T) {
	stale := Catalog{Items: []ItemGroup{{ID: "armour", Entries: []ItemEntry{{Type: "Adorned Coat"}, {Type: "Aegis Buckler"}}}}}
	// The last two share their Korean spelling with another base.
	for _, base := range []string{"Runeforged Adorned Coat", "Runeforged Aegis Buckler", "Runeforged Corsair Coat",
		"Runeforged Bulwark Tower Shield", "Runeforged Barricade Tower Shield"} {
		if got := magicBase(base, stale); got != base {
			t.Errorf("%s read as %q", base, got)
		}
	}
	item, err := ParseItem("아이템 종류: 갑옷\n아이템 희귀도: 마법\n튼튼한 룬벼림 치장된 외투 - 북극곰\n--------\n아이템 레벨: 80", stale)
	if err != nil || item.BaseType != "Runeforged Adorned Coat" {
		t.Errorf("base %q, %v", item.BaseType, err)
	}
}

// The unique names the Korean table had under an English name the trade
// site no longer uses are searched under the trade site's.
func TestKoreanUniquesUseTheTradeSitesEnglish(t *testing.T) {
	l := LocaleByLang("ko")
	for ko, want := range map[string]string{"비르나바스": "Byrnabas", "로라타의 파편": "Splinter of Lorrata", "도로의 전사": "The Road Warrior"} {
		if u, ok := l.uniques[ko]; !ok || u.en != want {
			t.Errorf("%s: %q, want %q", ko, u.en, want)
		}
	}
}

// The trade site renames items and lists gems before the game-language table
// has them (1.0.0b, 2026-12-16): a copy with the new or the old name is the
// same item, and the search gets the name the trade site has now.
func TestRenamedAndNewTradeNames(t *testing.T) {
	stale := Catalog{Items: []ItemGroup{{ID: "armour", Entries: []ItemEntry{{Type: "Reckoner Jacket"}}}}}
	for ko, want := range map[string]string{
		"룬벼림 청산인 재킷":  "Runeforged Reckoner Jacket",
		"룬벼림 고통 재킷":   "Runeforged Reckoner Jacket",
		"룬벼림 과중한 방어구": "Runeforged Overclad Armour",
		"룬벼림 처형자 방어구": "Runeforged Overclad Armour",
		"룬숙련 고통 재킷":   "Runemastered Torment Jacket",
	} {
		item, err := ParseItem("아이템 종류: 갑옷\n아이템 희귀도: 마법\n튼튼한 "+ko+" - 북극곰\n--------\n아이템 레벨: 80", stale)
		if err != nil || item.BaseType != want {
			t.Errorf("%s: base %q, %v", ko, item.BaseType, err)
		}
	}
	for en, want := range map[string]string{
		"Runeforged Reckoner Jacket": "룬벼림 청산인 재킷",
		"Runeforged Umbral Garb":     "룬벼림 그늘진 의복",
		"Runeforged Overclad Armour": "룬벼림 과중한 방어구",
		"Greatwolf's Bane":           "위대한 늑대의 파멸",
		"Compound Fracture":          "복합 분열",
		"Elemental Confluence":       "원소 합일",
		"Elemental Conflux":          "원소 융합",
		"Caged Mammoth":              "감금된 매머드",
	} {
		if got := KakaoSearchName(en); got != want {
			t.Errorf("%s is searched as %q, want %q", en, got, want)
		}
	}
	english, support := LocaleByLang("ko").GemEnglishNames()
	for ko, en := range map[string]string{"위대한 늑대의 파멸": "Greatwolf's Bane", "복합 분열": "Compound Fracture", "파열": "Compound Fracture", "원소 합일": "Elemental Confluence"} {
		if english[ko] != en || !support[ko] {
			t.Errorf("gem %s read as %q, support %t", ko, english[ko], support[ko])
		}
	}
	if u := LocaleByLang("ko").uniques["감금된 매머드"]; u.en != "Caged Mammoth" {
		t.Errorf("unique read as %q", u.en)
	}
}

// Patch 1.0.0c renamed three currencies. The Kakao trade site still lists them
// under the old names (2026-12-17): the game's new name and the old one are
// the same item, the app shows the game's, the search sends the site's.
func TestCurrenciesRenamedByThePatch(t *testing.T) {
	ko := LocaleByLang("ko")
	for en, names := range map[string][2]string{
		"Sanguar Resin":  {"혈귀 수지", "진홍 구리"},
		"Sanguar Thread": {"혈귀 실낱", "진홍 가죽"},
		"Sanguar Oil":    {"혈귀 성유", "진홍 은"},
	} {
		for _, name := range names {
			item, err := ParseItem("아이템 종류: 중첩 가능 화폐\n아이템 희귀도: 화폐\n"+name+"\n--------\n중첩 개수: 3/20", Catalog{})
			if err != nil || item.BaseType != en {
				t.Errorf("%s: base %q, want %q, %v", name, item.BaseType, en, err)
			}
		}
		if got := ko.ItemDisplayName(en); got != names[0] {
			t.Errorf("%s is shown as %q, want %q", en, got, names[0])
		}
		if got := KakaoSearchName(en); got != names[1] {
			t.Errorf("%s is searched as %q, want %q", en, got, names[1])
		}
	}
}

// The table has two gems named 원소 융합; the trade site now keeps the name for
// the active one. A gem copied without its class line is told by its name.
func TestKoreanGemClasses(t *testing.T) {
	for ko, want := range map[string][2]string{
		"원소 융합":      {"Elemental Conflux", "Skill Gems"},
		"원소 합일":      {"Elemental Confluence", "Support Gems"},
		"위대한 늑대의 파멸": {"Greatwolf's Bane", "Support Gems"},
	} {
		for _, class := range []string{"", "아이템 종류: 젬\n"} {
			item, err := ParseItem(class+"아이템 희귀도: 젬\n"+ko+"\n--------\n보조\n레벨: 1", Catalog{})
			if err != nil || item.BaseType != want[0] || item.Class != want[1] {
				t.Errorf("%q%s: %q, class %q, %v", class, ko, item.BaseType, item.Class, err)
			}
		}
	}
}

// An exceptional item with quality has both prefixes, in either order.
func TestKoreanQualityAndExceptional(t *testing.T) {
	catalog := Catalog{Items: []ItemGroup{{ID: "armour", Entries: []ItemEntry{{Type: "Bound Sandals"}}}}}
	base := LocaleByLang("ko").ItemDisplayName("Bound Sandals")
	for name, exceptional := range map[string]bool{"상급 특출난 " + base: true, "특출난 상급 " + base: true, "상급 " + base: false, "특출난 " + base: true} {
		item, err := ParseItem("아이템 종류: 장화\n아이템 희귀도: 일반\n"+name+"\n--------\n아이템 레벨: 80", catalog)
		if err != nil || item.BaseType != "Bound Sandals" || item.Exceptional != exceptional {
			t.Errorf("%s: %q, exceptional %t, %v", name, item.BaseType, item.Exceptional, err)
		}
	}
}

// A name a support and a skill gem have in common says nothing of the class:
// without the copied class line it stays what the tags make of it.
func TestSharedGemNameGivesNoClass(t *testing.T) {
	l := LocaleByLang("de")
	if !l.gemsShared["seelenentzug"] {
		t.Fatal("Seelenentzug is no longer shared; pick another name")
	}
	text := l.Translate("Seltenheit: Gemme\nSeelenentzug\n--------\nLevel: 1", Catalog{}, Catalog{})
	if strings.Contains(text, "Item Class:") {
		t.Errorf("a class was made up: %q", text)
	}
}

// What the app shows for a gem reads back as that gem.
func TestKoreanGemNamesReadBack(t *testing.T) {
	l := LocaleByLang("ko")
	for _, en := range []string{"Elemental Conflux", "Elemental Confluence", "Compound Fracture", "Greatwolf's Bane"} {
		if got := l.gems[strings.ToLower(l.GemDisplayName(en))].en; got != en {
			t.Errorf("%s is shown as %q, which reads as %q", en, l.GemDisplayName(en), got)
		}
	}
}

// A copy cut off after its rarity line is no item, and no reason to crash, nor
// are two of them run together.
func TestCutOffGemCopy(t *testing.T) {
	for _, raw := range []string{"아이템 희귀도: 젬", "아이템 희귀도: 젬\n", "Seltenheit: Gemme",
		"Seltenheit: Gemme\n--------\nSeltenheit: Gemme", "아이템 희귀도: 젬\n--------\n아이템 희귀도: 젬\n--------"} {
		if item, err := ParseItem(raw, Catalog{}); err == nil && item.BaseType != "" {
			t.Errorf("%q read as %q", raw, item.BaseType)
		}
	}
}
