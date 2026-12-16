package trade

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"poe2filter/internal/edition"
)

func TestTrimmedMean(t *testing.T) {
	cases := []struct {
		in      []float64
		want    float64
		samples int
	}{
		{nil, 0, 0},
		{[]float64{10, 20}, 15, 2},
		{[]float64{1, 50, 50, 50, 50}, 50, 4},                   // one outlier dropped
		{[]float64{1, 2, 100, 100, 100, 100, 100, 100}, 100, 6}, // two dropped
		{[]float64{256, 256, 512, 3_000_000}, 1024.0 / 3, 3},    // a troll price dropped
		{[]float64{50, 60, 70, 100, 140}, 92.5, 4},              // a spread kept (median 85)
		{[]float64{5_000_000}, 5_000_000, 1},                    // a lone price stays
	}
	for _, c := range cases {
		got, n := TrimmedMean(c.in)
		if got != c.want || n != c.samples {
			t.Errorf("%v: got %v/%d want %v/%d", c.in, got, n, c.want, c.samples)
		}
	}
}

func TestLimiterSpacingAndServerState(t *testing.T) {
	l := NewLimiter(0.5, parseRules("600:21600:3600"))
	now := time.Now()
	l.history = []time.Time{now}
	// 50% of 600 per 6h => one request every 72s.
	if d := l.nextSlot(now).Sub(now); d < 71*time.Second || d > 73*time.Second {
		t.Fatalf("spacing = %v, want ~72s", d)
	}

	// The user already burned the budget on the trade site: wait out the window.
	l2 := NewLimiter(0.5, nil)
	resp := &http.Response{StatusCode: 200, Header: http.Header{}}
	resp.Header.Set("X-Rate-Limit-Ip", "5:10:60,30:300:1800")
	resp.Header.Set("X-Rate-Limit-Ip-State", "1:10:0,20:300:0")
	l2.Observe(resp)
	if d := time.Until(l2.nextSlot(time.Now())); d < 290*time.Second {
		t.Fatalf("expected to wait for the 300s window, got %v", d)
	}

	// A 429 blocks for Retry-After.
	l3 := NewLimiter(0.5, parseRules("5:10:60"))
	r429 := &http.Response{StatusCode: 429, Header: http.Header{}}
	r429.Header.Set("Retry-After", "120")
	l3.Observe(r429)
	if d := time.Until(l3.nextSlot(time.Now())); d < 115*time.Second {
		t.Fatalf("expected ~120s block, got %v", d)
	}
}

func TestInteractiveLimiterUsesPermittedBurst(t *testing.T) {
	l := NewLimiter(0.5, parseRules("5:10:60,600:21600:3600"))
	l.SetEvenPacing(false)
	now := time.Now()
	l.history = []time.Time{now}
	if slot := l.nextSlot(now); slot.After(now) {
		t.Fatalf("one interactive request should not create a 6-hour-window pacing delay: %v", slot.Sub(now))
	}

	// 50% of the 5/10s rule permits two immediate requests, then waits for
	// that short window. The long-window cap is still enforced by nextSlot.
	l.history = append(l.history, now)
	if d := l.nextSlot(now).Sub(now); d < 9*time.Second || d > 11*time.Second {
		t.Fatalf("short burst limit = %v, want ~10s", d)
	}
}

func TestExceptionalSocketMin(t *testing.T) {
	if ExceptionalSocketMin("Boots") != 2 || ExceptionalSocketMin("Body Armours") != 3 || ExceptionalSocketMin("Rings") != 0 {
		t.Fatal("socket minimums wrong")
	}
}

func TestFetchListingCarriesTravelAndItemState(t *testing.T) {
	raw := []byte(`{"result":[{"id":"item-1","listing":{"hideout_token":"signed-item-token"},"item":{"identified":false,"fractured":true,"corrupted":true,"sanctified":true}}]}`)
	var response evaluatedFetchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Result) != 1 || response.Result[0].Listing.HideoutToken != "signed-item-token" {
		t.Fatalf("hideout token not decoded: %+v", response.Result)
	}
	if !response.Result[0].Item.Fractured || !response.Result[0].Item.Corrupted || !response.Result[0].Item.Sanctified {
		t.Fatalf("item states not decoded: %+v", response.Result[0].Item)
	}
	if response.Result[0].Item.Identified {
		t.Fatalf("unidentified state not decoded: %+v", response.Result[0].Item)
	}
}

// GGG files fractured and desecrated lines among the explicit mods, marked by
// "domain" (a real Absent Amulet listing, 2026-10-03); they must keep their
// kind so the market shows them as the game does.
func TestFetchListingReadsModDomains(t *testing.T) {
	raw := []byte(`{"result":[{"id":"amulet","listing":{"price":{"amount":8,"currency":"exalted"}},"item":{"typeLine":"Absent Amulet","fractured":true,
		"explicitMods":[
			{"description":"11% increased [Spell] Damage","flags":{"fractured":true},"domain":"fractured","hash":"stat.fractured.stat_2974417149","mods":[{"name":"Adept's","tier":"P5","level":16}]},
			{"description":"+16% to [Resistances|Chaos Resistance]","flags":{"desecrated":true},"domain":"desecrated","hash":"stat.desecrated.stat_2923486259","mods":[{"name":"of Expulsion","tier":"S3","level":56}]},
			{"description":"+50 to [Spirit|Spirit]","domain":"explicit","hash":"stat.explicit.stat_3981240776","mods":[{"name":"Countess'","tier":"P1","level":54}]}]}}]}`)
	var response evaluatedFetchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	mods := evaluatedListings(response, "")[0].Item.Mods
	want := []struct{ kind, tier string }{{"fractured", "P5"}, {"desecrated", "S3"}, {"explicit", "P1"}}
	if len(mods) != len(want) {
		t.Fatalf("got %d mods: %+v", len(mods), mods)
	}
	for i, w := range want {
		if mods[i].Type != w.kind || mods[i].Tier != w.tier {
			t.Errorf("mod %d = %s %s, want %s %s (%s)", i, mods[i].Type, mods[i].Tier, w.kind, w.tier, mods[i].Description)
		}
	}
}

// An Absent Amulet's skill comes in "grantedSkills" (a real listing,
// 2026-10-18), not among the properties.
func TestFetchListingReadsGrantedSkill(t *testing.T) {
	raw := []byte(`{"result":[{"id":"amulet","listing":{"price":{"amount":8,"currency":"exalted"}},"item":{"typeLine":"Absent Amulet",
		"properties":[{"name":"[Quality] ([Caster] Modifiers)","values":[["+50%",1]]}],
		"grantedSkills":[{"name":"Grants Skill","values":[["Level 18 Cast on Elemental Ailment",25]],"displayMode":0,"domain":"skill","hash":"stat.skill.cast_on_elemental_ailment"}]}}]}`)
	var response evaluatedFetchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	props := evaluatedListings(response, "")[0].Item.Properties
	if len(props) != 2 || props[1].Name != "Grants Skill" || props[1].Value != "Level 18 Cast on Elemental Ailment" {
		t.Fatalf("properties = %+v", props)
	}
}

// Each line names the affix behind it with its roll range; the card can show
// the range beside each number, as the game's own item text does.
func TestFetchListingReadsRollRanges(t *testing.T) {
	raw := []byte(`{"result":[{"id":"a","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"x","explicitMods":[
		{"description":"+28% to [Resistances|Chaos Resistance]","mods":[{"magnitudes":[{"min":"23","max":"29"}]}]},
		{"description":"[Curse|Curses] you inflict have infinite Duration","mods":[{"magnitudes":[{"min":"1","max":"1"}]}]},
		{"description":"42% reduced Duration of [Bleeding] on You","mods":[{"name":"of Alleviation","tier":"S4","magnitudes":[{"min":"-45","max":"-41"}]}]},
		{"description":"Adds 5 to 9 [Fire] Damage","mods":[{"magnitudes":[{"min":"3","max":"6"},{"min":"8","max":"12"}]}]},
		{"description":"+1 to Level of all [Skill|Skills]","mods":[{"magnitudes":[{"min":"1","max":"1"}]}]},
		{"description":"25% chance to gain 3 Charges","mods":[{"magnitudes":[{"min":"20","max":"30"}]}]},
		{"description":"Gain 10% of Damage for 4 seconds","mods":[{"magnitudes":[{"min":"8","max":"12"},{"min":"4","max":"4"}]}]},
		{"description":"1.5 Life Regeneration per second","mods":[{"magnitudes":[{"min":"1","max":"2"}]}]},
		{"description":"+150 to maximum Life","mods":[{"name":"A","tier":"P1","magnitudes":[{"min":"80","max":"99"}]},{"name":"B","tier":"P3","magnitudes":[{"min":"40","max":"59"}]}]},
		{"description":"no details"}]}}]}`)
	var response evaluatedFetchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	mods := evaluatedListings(response, "")[0].Item.Mods
	want := []string{"+28(23–29)% to Chaos Resistance", "", "42(41–45)% reduced Duration of Bleeding on You", "Adds 5(3–6) to 9(8–12) Fire Damage",
		"", "", "Gain 10(8–12)% of Damage for 4 seconds", "1.5(1–2) Life Regeneration per second", "", ""}
	for i, w := range want {
		if mods[i].Ranged != w {
			t.Errorf("%q: ranged %q, want %q", mods[i].Description, mods[i].Ranged, w)
		}
	}
	parts := mods[8].Parts
	if len(parts) != 2 || parts[0].Ranged != "+91–99(80–99) to maximum Life" || parts[1].Ranged != "+51–59(40–59) to maximum Life" {
		t.Errorf("summed line parts = %+v", parts)
	}
}

// What an item needs to be equipped comes in "requirements": by name on the
// English site, by the kind's number under another language's names. A 1
// after the value marks a requirement the item's modifiers have changed.
func TestFetchListingReadsRequirements(t *testing.T) {
	raw := []byte(`{"result":[
		{"id":"vest","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"Slipstrike Vest","requirements":[
			{"name":"Level","values":[["65",0]],"displayMode":0,"type":62},
			{"name":"[Dexterity|Dex]","values":[["121",1]],"displayMode":1,"type":64}]}},
		{"id":"wand","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"Driftwood Wand","requirements":[
			{"name":"Level","values":[["2",0]],"displayMode":0,"type":62,"suffix":"(gem)"}]}},
		{"id":"ru","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"x","requirements":[
			{"name":"Уровень","values":[["70",0]],"type":62},{"name":"Сила","values":[["80",0]],"type":63},
			{"name":"Интеллект","values":[["90",0]],"type":65}]}},
		{"id":"ring","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"Gold Ring"}}]}`)
	var response evaluatedFetchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	rows := evaluatedListings(response, "")
	want := []ItemRequirements{{Level: 65, Dex: 121, DexChanged: true}, {Level: 2}, {Level: 70, Str: 80, Int: 90}, {}}
	for i, w := range want {
		if got := rows[i].Item.Requires; got != w {
			t.Errorf("%s: requires %+v, want %+v", rows[i].ID, got, w)
		}
	}
}

// Gem listings come with "extended": [] (an empty array, not an object); that
// used to fail the whole fetch.
func TestFetchListingAcceptsArrayExtended(t *testing.T) {
	raw := []byte(`{"result":[
		{"id":"gem","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"Repulsion","frameType":4,"extended":[],
			"sockets":[{"group":0,"type":"gem"},{"group":1,"type":"gem"}],
			"properties":[{"name":"Level","values":[["20",1]]},{"name":"","values":[["19 Levels from Gem",0]]},{"name":"[Quality]","values":[["+20%",1]]}]}},
		{"id":"ring","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"typeLine":"Ruby Ring","extended":{"hashes":{"explicit":[["explicit.stat_3372524247",[0]]]}}}}]}`)
	var response evaluatedFetchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		t.Fatal(err)
	}
	listings := evaluatedListings(response, "")
	if len(listings) != 2 {
		t.Fatalf("got %d listings, want 2", len(listings))
	}
	if len(listings[0].Item.StatHashes) != 0 {
		t.Fatalf("gem hashes = %v, want none", listings[0].Item.StatHashes)
	}
	gem := listings[0].Item
	if gem.Rarity != "Gem" || gem.GemLevel != 20 || gem.GemSockets != 2 || gem.Sockets != 0 || gem.Quality != 20 {
		t.Fatalf("gem listing read wrong: %+v", gem)
	}
	if note := gem.Properties[1]; note.Name != "19 Levels from Gem" || note.Value != "" {
		t.Fatalf("nameless gem note = %+v", note)
	}
	if got := listings[1].Item.StatHashes; len(got) != 1 || got[0] != "stat_3372524247" {
		t.Fatalf("ring hashes = %v", got)
	}
}

func TestFormatTradeProperty(t *testing.T) {
	cases := []struct {
		name      string
		values    [][]interface{}
		wantName  string
		wantValue string
	}{
		{"Recovers {0} Life over {1} Seconds", [][]interface{}{{"920", 0}, {"3", 0}}, "Recovers 920 Life over 3 Seconds", ""},
		{"Consumes {0} of {1} Charges on use", [][]interface{}{{"22", 0}, {"75", 0}}, "Consumes 22 of 75 Charges on use", ""},
		{"[Quality]", [][]interface{}{{"+20%", 1}}, "Quality", "+20%"},
		{"[Flask|Kalguuran Flask]", nil, "Kalguuran Flask", ""},
		{"Elemental Damage", [][]interface{}{{"4-233", 6}, {"1-43", 5}}, "Elemental Damage", "4-233, 1-43"},
	}
	for _, c := range cases {
		name, value := formatTradeProperty(c.name, c.values)
		if name != c.wantName || value != c.wantValue {
			t.Errorf("%q → %q / %q, want %q / %q", c.name, name, value, c.wantName, c.wantValue)
		}
	}
}

// The expected numbers are the listing's own weapon values as the trade site
// shows them: average hit times attacks per second.
func TestAddWeaponDPS(t *testing.T) {
	item := EvaluatedItem{Properties: []EvaluatedProperty{
		{Name: "Physical Damage", Value: "47-188"},
		{Name: "Elemental Damage", Value: "118-185, 5-109"},
		{Name: "Attacks per Second", Value: "1.65"},
	}}
	addWeaponDPS(&item)
	if item.PhysicalDPS != 193.88 || item.ElementalDPS != 344.03 || item.DPS != 537.9 {
		t.Fatalf("pdps=%v edps=%v dps=%v", item.PhysicalDPS, item.ElementalDPS, item.DPS)
	}
	armour := EvaluatedItem{Properties: []EvaluatedProperty{{Name: "Armour", Value: "934"}}}
	addWeaponDPS(&armour)
	if armour.DPS != 0 || len(armour.Properties) != 1 {
		t.Fatalf("non-weapon got DPS: %+v", armour)
	}
}

// A 429 names the exceeded window in X-Rate-Limit-Ip-State; the status must
// keep that name even though Retry-After arrives in the same response.
func TestQuotaStatusNamesThePenaltyWindow(t *testing.T) {
	l := NewLimiter(0.8, nil)
	resp := &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}}
	resp.Header.Set("X-Rate-Limit-Ip", "5:10:60,15:60:300,30:300:1800")
	resp.Header.Set("X-Rate-Limit-Ip-State", "3:10:0,16:60:300,20:300:0")
	resp.Header.Set("Retry-After", "300")
	l.Observe(resp)
	st := l.Status()
	if st.RestrictedWindowSec != 60 || time.Until(st.RestrictedUntil) < 290*time.Second {
		t.Fatalf("penalty not named: %+v", st)
	}
	if st.WaitReason != WaitPenalty || st.WaitSec < 290 {
		t.Errorf("wait: %+v", st)
	}
	if len(st.Windows) != 3 || st.Windows[1].Hits != 16 || st.Windows[1].Limit != 15 || st.Windows[1].Allowed != 12 {
		t.Errorf("windows: %+v", st.Windows)
	}

	// A bare 429 (no state header) is a penalty of unknown origin.
	bare := &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{}}
	bare.Header.Set("Retry-After", "900")
	l.Observe(bare)
	if st := l.Status(); st.RestrictedWindowSec != 0 || time.Until(st.RestrictedUntil) < 890*time.Second {
		t.Errorf("bare 429: %+v", st)
	}
}

// Requests sent after the last server count are added to it.
func TestQuotaStatusCountsOwnRequestsSinceLastResponse(t *testing.T) {
	l := NewLimiter(0.8, nil)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}}
	resp.Header.Set("X-Rate-Limit-Ip", "5:10:60,15:60:300")
	resp.Header.Set("X-Rate-Limit-Ip-State", "2:10:0,9:60:0")
	l.Observe(resp)
	l.SetEvenPacing(false)
	time.Sleep(5 * time.Millisecond) // a request always follows the response it is counted after
	if err := l.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := l.Status()
	if st.Windows[0].Hits != 3 || st.Windows[1].Hits != 10 || st.WaitSec != 0 {
		t.Errorf("status: %+v", st)
	}
}

// Cloudflare answers with an HTML page instead of JSON; that is a block, a
// JSON refusal with the same status is not.
func TestAPIErrorRecognisesBotProtectionPage(t *testing.T) {
	page := &APIError{Status: 405, Body: `<html> <head><title>405 Not Allowed</title></head> <body> <center>openresty</center> <script>window.__CF$cv$params={}</script>`}
	if !page.Blocked() {
		t.Error("Cloudflare page not seen as a block")
	}
	if (&APIError{Status: 400, Body: `<html>bad request</html>`}).Blocked() || (&APIError{Status: 403, Body: `{"error":{"code":6,"message":"Forbidden"}}`}).Blocked() {
		t.Error("a plain refusal was taken for a block")
	}
}

// Listings fetched in another language keep their names on screen, and the
// English property names still drive DPS, quality and gem level.
func TestListingsInAnotherLanguage(t *testing.T) {
	PropertyNames["de"] = map[string]string{"Physischer Schaden": "Physical Damage", "Angriffe pro Sekunde": "Attacks per Second",
		"Qualität": "Quality"}
	FetchHosts["de"] = "de.pathofexile.com"
	defer func() { delete(PropertyNames, "de"); delete(FetchHosts, "de") }()
	if got := new(Client).fetchBase("de"); got != "https://de.pathofexile.com/api/trade2" || new(Client).fetchBase("") != edition.International().APIBase() {
		t.Fatalf("fetch base %q", got)
	}
	var response evaluatedFetchResponse
	raw := `{"result":[{"id":"a","listing":{"price":{"amount":1,"currency":"exalted"}},"item":{"name":"","typeLine":"Klinge","baseType":"Klinge","rarity":"Rare",
		"properties":[{"name":"Qualität","values":[["+20%",1]]},{"name":"Physischer Schaden","values":[["10-20",1]]},{"name":"Angriffe pro Sekunde","values":[["1.50",1]]}]}}]}`
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		t.Fatal(err)
	}
	item := evaluatedListings(response, "de")[0].Item
	if item.Quality != 20 || item.PhysicalDPS != 22.5 || item.Properties[1].Name != "Physischer Schaden" {
		t.Fatalf("%+v", item)
	}
}
