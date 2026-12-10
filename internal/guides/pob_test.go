package guides

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func encodeCode(t *testing.T, xml []byte) string {
	t.Helper()
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(xml); err != nil {
		t.Fatal(err)
	}
	w.Close()
	return base64.URLEncoding.EncodeToString(buf.Bytes())
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDecodePoBCode(t *testing.T) {
	xml := readFixture(t, "build_variants.xml")
	code := encodeCode(t, xml)
	for name, in := range map[string]string{
		"url-safe padded":   code,
		"unpadded":          strings.TrimRight(code, "="),
		"standard alphabet": strings.NewReplacer("-", "+", "_", "/").Replace(code),
		"wrapped lines":     code[:40] + "\r\n" + code[40:80] + "\n  " + code[80:],
	} {
		got, err := DecodePoBCode(in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, xml) {
			t.Fatalf("%s: decoded XML differs", name)
		}
	}
	for _, bad := range []string{"", "not a code!", base64.RawURLEncoding.EncodeToString([]byte("plain text, no zlib"))} {
		if _, err := DecodePoBCode(bad); err == nil {
			t.Errorf("DecodePoBCode(%q) accepted bad input", bad)
		}
	}
}

type fakeNamer map[string]string

func (f fakeNamer) Gem(en string) string  { return f[en] }
func (f fakeNamer) Item(en string) string { return f[en] }

func TestParseBuildVariants(t *testing.T) {
	names := fakeNamer{
		"Permafrost Bolts": "영구 동결 볼트", "Fragmentation Rounds": "파편 탄환", "Ice Bite I": "얼음 물기 I",
		"Blackfire Crossbow": "흑염 쇠뇌", "Stone Charm": "돌 호신부", "The Sunken Vessel": "가라앉은 함선",
		"Knight Armour": "기사 갑옷", "Wooden Club": "나무 곤봉",
	}
	b, err := ParseBuild(readFixture(t, "build_variants.xml"), names)
	if err != nil {
		t.Fatal(err)
	}
	if b.Game != "poe2" || b.Class != "Mercenary" || b.Ascendancy != "Witchhunter" || b.Level != 90 {
		t.Fatalf("header = %+v", b)
	}
	if b.Notes != "Fixture build for the guide tab tests." {
		t.Errorf("notes = %q", b.Notes)
	}
	var titles []string
	for _, v := range b.Variants {
		titles = append(titles, v.Title)
	}
	if got := strings.Join(titles, "|"); got != "Lv 1-12|레벨 30|Act 4-6|Endgame" {
		t.Fatalf("variants = %s", got)
	}
	lv, l30, act, end := b.Variants[0], b.Variants[1], b.Variants[2], b.Variants[3]
	if !l30.Active || lv.Active {
		t.Errorf("active variant should be the skill set PoB had open (레벨 30)")
	}
	// Skills: Korean names, support flag, a gem without nameSpec named from its id.
	if g := lv.Skills[0].Gems; len(g) != 2 || g[0].NameKO != "영구 동결 볼트" || g[0].Support || !g[1].Support || g[1].Level != 1 {
		t.Errorf("Lv 1-12 gems = %+v", g)
	}
	if g := l30.Skills[0].Gems[1]; g.Name != "Concentrated Area" || g.Enabled || !g.Support {
		t.Errorf("gem from skill id = %+v", g)
	}
	// Item sets join by title even in another order; empty slots are skipped
	// and weapons and armour come before charms.
	if len(end.Items) != 3 {
		t.Fatalf("Endgame items = %+v", end.Items)
	}
	if end.Items[0].Slot != "Weapon 1" || end.Items[1].Slot != "Body Armour" || end.Items[2].Slot != "Charm 1" {
		t.Errorf("Endgame slot order = %s, %s, %s", end.Items[0].Slot, end.Items[1].Slot, end.Items[2].Slot)
	}
	weapon := end.Items[0]
	if weapon.Rarity != "RARE" || weapon.Name != "Chimeric Core" || weapon.Base != "Blackfire Crossbow" || weapon.BaseKO != "흑염 쇠뇌" {
		t.Errorf("rare = %+v", weapon)
	}
	if strings.Join(weapon.Mods, "|") != "32% increased Physical Damage|118% increased Physical Damage|Adds 1 to 82 Lightning Damage" {
		t.Errorf("mods = %q", weapon.Mods)
	}
	if u := end.Items[1]; u.Rarity != "UNIQUE" || u.NameKO != "가라앉은 함선" || u.Base != "Knight Armour" {
		t.Errorf("unique = %+v", u)
	}
	if c := end.Items[2]; c.Rarity != "MAGIC" || c.Base != "Stone Charm" || c.BaseKO != "돌 호신부" {
		t.Errorf("magic = %+v", c)
	}
	if len(act.Items) != 0 || act.Tree != "" {
		t.Errorf("Act 4-6 has no item set or tree: %+v", act)
	}
	if lv.Tree != "Lv 1-12" || end.Tree != "Endgame" {
		t.Errorf("trees = %q, %q", lv.Tree, end.Tree)
	}
	// Levels read from the titles.
	want := [][2]int{{1, 12}, {30, 0}, {40, 66}, {80, 0}}
	for i, v := range b.Variants {
		if v.MinLevel != want[i][0] || v.MaxLevel != want[i][1] {
			t.Errorf("%s levels = %d-%d, want %v", v.Title, v.MinLevel, v.MaxLevel, want[i])
		}
	}
}

func TestParseBuildWithoutSets(t *testing.T) {
	xml := `<PathOfBuilding2><Build level="1" className="Warrior" ascendClassName="None"/>
  <Items activeItemSet="1"><Item id="1">
Rarity: RARE
Old Hammer
Wooden Club
Implicits: 0
+15 to maximum Life
</Item><Slot name="Weapon 1" itemId="1"/></Items>
  <Skills><Skill enabled="true" label="Mapping"><Gem nameSpec="Boneshatter" skillId="Boneshatter" gemId="Metadata/Items/Gem/SkillGemBoneshatter" level="1" quality="0" enabled="true"/></Skill></Skills>
</PathOfBuilding2>`
	b, err := ParseBuild([]byte(xml), nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Ascendancy != "" || b.Name != "Warrior Lv 1" || len(b.Variants) != 1 {
		t.Fatalf("build = %+v", b)
	}
	v := b.Variants[0]
	if !v.Active || v.Title != "" || len(v.Skills) != 1 || v.Skills[0].Label != "Mapping" || len(v.Items) != 1 || v.Items[0].Base != "Wooden Club" {
		t.Fatalf("variant = %+v", v)
	}
	if _, err := ParseBuild([]byte(`<html><body>nope</body></html>`), nil); err == nil {
		t.Error("ParseBuild accepted a non-PoB document")
	}
}

func TestLevelRange(t *testing.T) {
	for title, want := range map[string][2]int{
		"lvl 1-11":                   {1, 11},
		"12-17":                      {12, 17},
		"Lvl 32 (Cyclone Swap)":      {32, 0},
		"Lv.45":                      {45, 0},
		"레벨 30":                      {30, 0},
		"30레벨 전환":                    {30, 0},
		"61 Crit Swap":               {61, 0},
		"61-Early Maps":              {61, 0},
		"Act 2":                      {15, 28},
		"Act 4-6":                    {40, 66},
		"3장":                         {28, 40},
		"Early Maps":                 {65, 0},
		"Endgame Red Maps":           {80, 0},
		"엔드게임":                       {80, 0},
		"Lvl 100 Giga Endgame":       {100, 0},
		"Headhunter - Warden":        {0, 0},
		"Tornado shot - point blank": {0, 0},
		"":                           {0, 0},
	} {
		lo, hi := LevelRange(title)
		if lo != want[0] || hi != want[1] {
			t.Errorf("LevelRange(%q) = %d-%d, want %d-%d", title, lo, hi, want[0], want[1])
		}
	}
}

func TestMatchVariant(t *testing.T) {
	vs := []Variant{}
	for _, title := range []string{"Lv 1-12", "레벨 30", "Act 4-6", "Endgame", "Bossing"} {
		lo, hi := LevelRange(title)
		vs = append(vs, Variant{Title: title, MinLevel: lo, MaxLevel: hi})
	}
	for level, want := range map[int]int{
		// 13-29: nothing holds the level; the latest start below it is Lv 1-12.
		0: -1, 1: 0, 12: 0, 13: 0, 29: 0,
		// "레벨 30" lasts until Act 4-6 starts at 40.
		30: 1, 39: 1, 40: 2, 45: 2, 66: 2, 67: 2, 80: 3, 95: 3,
	} {
		if got := MatchVariant(vs, level); got != want {
			t.Errorf("MatchVariant(level %d) = %d, want %d", level, got, want)
		}
	}
	if MatchVariant([]Variant{{Title: "Starter"}, {Title: "Uber"}}, 50) != -1 {
		t.Error("titles without levels should give no suggestion")
	}
}

func TestShareRawURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://pobb.in/N3gYgW-Ws4IK":           "https://pobb.in/N3gYgW-Ws4IK/raw",
		"pobb.in/N3gYgW-Ws4IK/raw":               "https://pobb.in/N3gYgW-Ws4IK/raw",
		"https://pobb.in/u/someone/N3gYgW-Ws4IK": "https://pobb.in/N3gYgW-Ws4IK/raw",
		"https://poe.ninja/poe2/pob/1a2b3":       "https://poe.ninja/poe2/pob/raw/1a2b3",
		"https://poe.ninja/poe1/pob/raw/9a72a":   "https://poe.ninja/poe1/pob/raw/9a72a",
		"https://poe.ninja/pob/9a72a":            "https://poe.ninja/poe2/pob/raw/9a72a",
	} {
		if got, ok := ShareRawURL(in); !ok || got != want {
			t.Errorf("ShareRawURL(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"https://example.com/abc", "https://pobb.in/", "https://poe.ninja/poe2/builds/x", "https://pobb.in/../../etc"} {
		if got, ok := ShareRawURL(bad); ok {
			t.Errorf("ShareRawURL(%q) = %q, want refusal", bad, got)
		}
	}
}

func TestLoadBuildXML(t *testing.T) {
	xml := readFixture(t, "build_variants.xml")
	code := encodeCode(t, xml)
	f := NewFetcher(t.TempDir())
	ctx := context.Background()

	got, err := f.LoadBuildXML(ctx, "  "+code+"\n")
	if err != nil || !bytes.Equal(got, xml) {
		t.Fatalf("code: %v", err)
	}
	if got, err = f.LoadBuildXML(ctx, "testdata/build_variants.xml"); err != nil || !bytes.Equal(got, xml) {
		t.Fatalf("file: %v", err)
	}
	if _, err = f.LoadBuildXML(ctx, "testdata/missing.xml"); err == nil {
		t.Error("missing file accepted")
	}
	if _, err = f.LoadBuildXML(ctx, "https://example.com/build"); err == nil {
		t.Error("unknown site accepted")
	}

	// A share link is fetched through the client (here a test server).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/abcDEF123/raw" || !strings.Contains(r.Header.Get("User-Agent"), "OpenPoE2-Overlay-KR/") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(code))
	}))
	defer srv.Close()
	f.Client = srv.Client()
	f.Client.Transport = rewrite{srv.URL}
	if got, err = f.LoadBuildXML(ctx, "https://pobb.in/abcDEF123"); err != nil || !bytes.Equal(got, xml) {
		t.Fatalf("link: %v", err)
	}
}

// rewrite sends every request to the test server.
type rewrite struct{ to string }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u := *req.URL
	target, _ := http.NewRequest(req.Method, r.to+u.Path, nil)
	target.Header = req.Header
	return http.DefaultTransport.RoundTrip(target.WithContext(req.Context()))
}

func TestBuildShopRegex(t *testing.T) {
	items := []Item{
		{Slot: "Weapon 1", Rarity: "RARE", Name: "Chimeric Core", Base: "Blackfire Crossbow", BaseKO: "흑염 쇠뇌"},
		{Slot: "Body Armour", Rarity: "UNIQUE", Name: "The Sunken Vessel", Base: "Knight Armour", NameKO: "가라앉은 함선", BaseKO: "기사 갑옷"},
		{Slot: "Ring 1", Rarity: "RARE", Base: "Ruby Ring", BaseKO: "루비 반지"},
		{Slot: "Ring 2", Rarity: "RARE", Base: "Ruby Ring", BaseKO: "루비 반지"},
		{Slot: "Charm 1", Rarity: "MAGIC", Base: "Stone Charm"},
	}
	ko := BuildShopRegex(items, true, ShopRegexLimit)
	if ko.Text != `"흑염 쇠뇌|가라앉은 함선|루비 반지|Stone Charm"` {
		t.Errorf("ko = %s", ko.Text)
	}
	en := BuildShopRegex(items, false, ShopRegexLimit)
	if en.Text != `"blackfire crossbow|the sunken vessel|ruby ring|stone charm"` {
		t.Errorf("en = %s", en.Text)
	}
	// Within the limit, the later items give way.
	short := BuildShopRegex(items, false, 40)
	if len([]rune(short.Text)) > 40 || short.Text != `"blackfire crossbow|the sunken vessel"` || len(short.Omitted) != 2 {
		t.Errorf("limited = %s (omitted %v)", short.Text, short.Omitted)
	}
	// Regex characters in names are escaped.
	odd := BuildShopRegex([]Item{{Rarity: "UNIQUE", Name: "Kaom's Heart (Legacy)"}}, false, ShopRegexLimit)
	if odd.Text != `"kaom's heart \(legacy\)"` {
		t.Errorf("escaped = %s", odd.Text)
	}
	if empty := BuildShopRegex(nil, true, ShopRegexLimit); empty.Text != "" {
		t.Errorf("empty = %q", empty.Text)
	}
}

func TestLinkAllowed(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://poe2.kakaogames.com/community/post/1278":       true,
		"https://www.pathofexile.com/forum/view-thread/4016665": true,
		"https://poe2db.tw/kr/Ice_Shot":                         true,
		"http://poe2db.tw/kr/Ice_Shot":                          false,
		"https://evil.example/poe2db.tw":                        false,
		"https://user@poe2db.tw/kr":                             false,
		"file:///C:/Windows":                                    false,
	} {
		if got := LinkAllowed(raw); got != want {
			t.Errorf("LinkAllowed(%q) = %v", raw, got)
		}
	}
}
