package overlay

import "testing"

// A rare ring copied from the Korean client, with the modifier headers the
// game adds, is read down to its modifiers: each Korean line finds its trade
// stat through the Korean catalog and keeps its affix side, tier and roll.
// The catalogs here are cut down and made up; the real wording is the
// trade site's.
func TestKoreanRareRingReadsItsModifiers(t *testing.T) {
	catalog := func(life, lightning, fire string) Catalog {
		return Catalog{Stats: []StatGroup{
			{ID: "explicit", Entries: []StatEntry{
				{ID: "explicit.stat_3299347043", Text: life, Type: "explicit"},
				{ID: "explicit.stat_1671376347", Text: lightning, Type: "explicit"},
			}},
			{ID: "implicit", Entries: []StatEntry{
				{ID: "implicit.stat_3372524247", Text: fire, Type: "implicit"},
			}},
		}}
	}
	english := catalog("+# to maximum Life", "+#% to Lightning Resistance", "+#% to Fire Resistance")
	korean := catalog("최대 생명력 +#", "번개 저항 +#%", "화염 저항 +#%")
	LocaleCatalog = func(lang string) (Catalog, error) {
		if lang != "ko" {
			t.Errorf("catalog asked for %q", lang)
		}
		return korean, nil
	}
	defer func() { LocaleCatalog = nil }()
	raw := "아이템 종류: 반지\n아이템 희귀도: 희귀\n파멸 고리\n루비 반지\n--------\n아이템 레벨: 83\n--------\n" +
		"{ 고정 속성 부여 }\n화염 저항 +25(20-30)%\n--------\n" +
		"{ 접두어 속성 부여 \"건강한\" (등급: 2) }\n최대 생명력 +70(70-84)\n" +
		"{ 접미어 속성 부여 \"번개의\" (등급: 3) }\n번개 저항 +31(31-35)%"
	item, err := ParseItem(raw, english)
	if err != nil {
		t.Fatal(err)
	}
	if item.Lang != "ko" || item.Class != "Rings" || item.Rarity != "rare" || item.BaseType != "Ruby Ring" ||
		item.DisplayBase != "루비 반지" || item.ItemLevel != 83 {
		t.Fatalf("item %q %q %q %q (%q) ilvl %d", item.Lang, item.Class, item.Rarity, item.BaseType, item.DisplayBase, item.ItemLevel)
	}
	type want struct {
		stat, typ, affix string
		tier             int
		value            float64
	}
	wants := []want{
		{"implicit.stat_3372524247", "implicit", "", 0, 25},
		{"explicit.stat_3299347043", "explicit", "prefix", 2, 70},
		{"explicit.stat_1671376347", "explicit", "suffix", 3, 31},
	}
	mods := ownMods(item.Mods)
	if len(mods) != len(wants) {
		t.Fatalf("mods %+v", mods)
	}
	for i, w := range wants {
		m := mods[i]
		if m.StatID != w.stat || m.Type != w.typ || m.Affix != w.affix || m.Tier != w.tier || len(m.Values) == 0 || m.Values[0] != w.value {
			t.Errorf("mod %d: %s %s %s T%d %v, want %+v", i, m.StatID, m.Type, m.Affix, m.Tier, m.Values, w)
		}
	}
}
