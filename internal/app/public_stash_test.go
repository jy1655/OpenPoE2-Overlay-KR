package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"poe2filter/internal/edition"
	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

func TestPublicAndLegacyPriceHistoryScopes(t *testing.T) {
	c := trade.NewClient(edition.Kakao(), "Standard", 1)
	cfg := overlay.DefaultSettings()
	cfg.StashAccount = "Example#1234"
	cfg.StashTabs = "Maps\nGear"
	current := scopeFor(c, cfg)
	legacy := stashScope{edition.Kakao().Host(), "Standard", cfg.StashAccount, cfg.StashCurrency, cfg.StashAmount, []string{"Gear", "Maps"}}
	if current.Currency != "" || current.Amount != 0 || current.file("") == legacy.file("") {
		t.Fatal(current)
	}
	cfg.StashPriceFallback = true
	if scopeFor(c, cfg).file("") != legacy.file("") {
		t.Fatal("existing price-filtered history lost")
	}
}

func TestEquipmentComparablePrices(t *testing.T) {
	r := trade.EvaluatedListing{Account: "Seller", Item: trade.EvaluatedItem{Rarity: "Rare", BaseType: "Gold Ring", ExplicitStats: []string{"explicit.stat_1"}}}
	p := PublicStashItem{Source: "unknown"}
	evaluate := func(ctx context.Context, q trade.EvaluateRequest) (trade.Evaluation, error) {
		if q.BaseType != "Gold Ring" || q.Rarity != "rare" || len(q.Stats) != 1 || q.Stats[0].ID != "explicit.stat_1" {
			t.Fatal(q)
		}
		return trade.Evaluation{Listings: []trade.EvaluatedListing{{Account: "Seller", Currency: "divine", Amount: 99}, {Account: "a", Currency: "exalted", Amount: 6}, {Account: "b", Currency: "chaos", Amount: 2}}}, nil
	}
	err := priceEquipment(t.Context(), evaluate, r, &prices.Snapshot{Rates: prices.Rates{ChaosEx: 2}}, &p)
	if err != nil || p.ValueEx != 5 || p.Samples != 2 || p.Source != "comparable" {
		t.Fatal(p, err)
	}
}

func TestListedValuesAndTabHistory(t *testing.T) {
	snap := &prices.Snapshot{Rates: prices.Rates{ChaosEx: 2}, UniqueBases: map[string]prices.UniqueBase{"Ring": {MaxEx: 400, Uniques: []prices.Unique{{Name: "Known", ValueEx: 17, Listings: 5}}}}}
	x, y := 14, 2
	r := trade.EvaluatedListing{Stash: trade.StashPosition{Name: "Quad", X: &x, Y: &y}, Stack: 3, W: 2, H: 3, Item: trade.EvaluatedItem{BaseType: "Chaos Orb"}}
	p := valueListed(r, snap, nil)
	if p.ValueEx != 6 || p.Count != 3 || p.Source != "exchange" {
		t.Fatal(p)
	}
	r.Item = trade.EvaluatedItem{Rarity: "Unique", Name: "Unknown", BaseType: "Ring"}
	u := valueListed(r, snap, nil)
	if u.Source != "unknown" || u.ValueEx != 0 {
		t.Fatal(u)
	}
	r.Stack = 1
	r.Item.Name = "Known"
	r.Stash.Name = "Normal"
	known := valueListed(r, snap, nil)
	if known.ValueEx != 17 || known.Samples != 5 {
		t.Fatal(known)
	}
	first := summarizeStash(stashBook{}, []PublicStashItem{p, u, known}, nil, snap, time.Now())
	next := summarizeStash(first, []PublicStashItem{p, u}, nil, snap, time.Now())
	latest := next.History[1]
	if latest.Ex != 6 || latest.Unknown != 1 || *latest.Delta != -17 || len(latest.Tabs) != 2 || *latest.Tabs[0].Delta != -17 {
		t.Fatal(latest)
	}
	for _, side := range []int{12, 24} {
		g := invscan.StashGuess(1440, side)
		v := tradeStashView(next, "chaos", "Quad", g, 1)
		if v.Total != 3 || *v.Delta != -8.5 {
			t.Fatal(v)
		}
		if side == 12 && len(v.Marks) != 0 {
			t.Fatal("out of bounds", v)
		}
		if side == 24 && (len(v.Marks) != 1 || v.Marks[0] != (stashMark{Col: 14, Row: 2, W: 2, H: 3, Value: 3})) {
			t.Fatal(v)
		}
		if v := tradeStashView(next, "chaos", "", g, 1); len(v.Marks) != 0 {
			t.Fatal("unbound tab highlighted")
		}
	}
	normal := p
	normal.Tab = "Normal"
	normal.X, normal.Y = 3, 4
	normalView := tradeStashView(summarizeStash(first, []PublicStashItem{normal}, nil, snap, time.Now()), "exalted", "Normal", invscan.StashGuess(1080, 12), 1)
	if len(normalView.Marks) != 1 || normalView.Marks[0].Col != 3 || normalView.Marks[0].Row != 4 || normalView.Marks[0].H != 3 {
		t.Fatal(normalView.Marks)
	}
	raw, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "history.json")
	if err := prices.WriteFileAtomic(path, raw); err != nil {
		t.Fatal(err)
	}
	var state publicStashState
	if err := state.load(path); err != nil || len(state.book.History) != 2 {
		t.Fatal(err)
	}
	other := path + "-other"
	if err := os.WriteFile(other, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := state.load(other); err == nil || state.path != path {
		t.Fatal("broken history replaced")
	}
}

func TestDeleteLatestStashRestoresDetailsAndRejectsStaleDelete(t *testing.T) {
	st := publicStashState{path: filepath.Join(t.TempDir(), "stash.json")}
	st.book = stashBook{History: []StashSummary{{At: 1}, {At: 2}, {At: 3}}, Items: []PublicStashItem{{Name: "latest"}}, Prior: map[int64]stashDetail{2: {Items: []PublicStashItem{{Name: "previous"}}, DivineEx: 91}}}
	if err := st.deleteLatest(2); err == nil {
		t.Fatal("stale delete")
	}
	if err := st.deleteLatest(3); err != nil {
		t.Fatal(err)
	}
	var disk publicStashState
	if err := disk.load(st.path); err != nil {
		t.Fatal(err)
	}
	if len(disk.book.History) != 2 || disk.book.Items[0].Name != "previous" || disk.book.DivineEx != 91 {
		t.Fatal(disk.book)
	}
	if err := disk.deleteLatest(2); err != nil || !disk.book.DetailsMissing || len(disk.book.Items) != 0 {
		t.Fatal(err, disk.book)
	}
	if err := disk.deleteLatest(1); err != nil || len(disk.book.History) != 0 {
		t.Fatal(err, disk.book)
	}
	if err := disk.deleteLatest(1); err == nil {
		t.Fatal("empty delete")
	}
}
