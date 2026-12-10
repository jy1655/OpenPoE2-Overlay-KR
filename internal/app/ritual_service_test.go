package app

import (
	"image"
	"math"
	"testing"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

func specialSnap() *prices.Snapshot {
	return &prices.Snapshot{Rates: prices.Rates{DivineEx: 100, ChaosEx: 10}, Currency: []prices.CurrencyPrice{
		{Name: "Orb of Transmutation", ValueEx: 0.02},
		{Name: "Omen of Light", ValueEx: 50},
		{Name: "Essence of Battle", ValueEx: 0.5},
	}}
}

func TestSpecialValue(t *testing.T) {
	slot := func(item string, stack, x int) invscan.SpecialSlotRead {
		return invscan.SpecialSlotRead{SpecialSlot: invscan.SpecialSlot{Name: item, Rect: image.Rect(x, 10, x+70, 80)}, Item: item, Marks: invscan.Marks{Stack: stack}}
	}
	read := invscan.SpecialRead{Kind: "orbs", Slots: []invscan.SpecialSlotRead{
		slot("Orb of Transmutation", 500, 0),
		slot("Divine Orb", 3, 80),
		slot("Exalted Orb", 40, 160),
		slot("Unpriced Thing", 2, 240),
		{SpecialSlot: invscan.SpecialSlot{Free: true, Rect: image.Rect(320, 10, 390, 80)}, Marks: invscan.Marks{Stack: 4}},
	}}
	// The free slot's icon shows Exalted Orbs.
	namer := func(s invscan.SpecialSlotRead) string {
		if s.Free {
			return "Exalted Orb"
		}
		return s.Item
	}
	v := specialValue(read, specialSnap(), "divine", namer)
	if v.Kind != "orbs" || v.Unit != "div" || v.Unknown != 1 || len(v.Slots) != 5 {
		t.Fatalf("%+v", v)
	}
	// 500×0.02 + 3×100 + 44×1 = 354 ex = 3.54 div.
	if math.Abs(v.Total-3.54) > 1e-9 {
		t.Fatalf("total %v", v.Total)
	}
	if v.Slots[0].Value != 0.1 || v.Slots[0].Count != 500 || v.Slots[1].Value != 3 || v.Slots[3].Value != 0 || v.Slots[4].Name != "Exalted Orb" || v.Slots[0].X != 0 || v.Slots[1].W != 70 {
		t.Fatalf("slots %+v", v.Slots)
	}
	if len(v.Items) != 3 || v.Items[0].Name != "Divine Orb" || v.Items[1].Name != "Exalted Orb" || v.Items[1].Count != 44 {
		t.Fatalf("items %+v", v.Items)
	}
	if v := specialValue(read, nil, "divine", namer); v.Message != "prices" {
		t.Fatalf("no prices: %+v", v)
	}
}

func TestRitualValueRanksByTribute(t *testing.T) {
	g := invscan.Grid{X: 100, Y: 200, Cell: 70, Cols: 12, Rows: 10}
	cell := func(name string, stack, col, row int) invscan.Cell {
		c := invscan.Cell{Col: col, Row: row, Marks: invscan.Marks{Stack: stack}, Result: invscan.Result{Icon: -1}}
		if name != "" {
			c.Result = invscan.Result{Icon: 0, Entries: []invscan.Entry{{Name: name}}}
		}
		return c
	}
	cells := []invscan.Cell{
		cell("Omen of Light", 1, 0, 0),     // 50 ex, cost 1000 read: 5 per 100
		cell("Divine Orb", 1, 1, 0),        // 100 ex, cost 4000 read: 2.5 per 100
		cell("Essence of Battle", 3, 2, 0), // 1.5 ex, cost not read
		cell("", 1, 3, 0),                  // gear: no label, the tooltip named it
		cell("", 1, 4, 0),                  // gear the tooltip never named
		cell("Divine Orb", 2, 5, 1),        // 200 ex, costs more than at hand
	}
	costs := map[[2]int]ritualCost{
		{0, 0}: {name: "Omen of Light", cost: 1000},
		{1, 0}: {name: "Divine Orb", cost: 4000},
		{3, 0}: {name: "Omen of Light", cost: 2000},
		{5, 1}: {name: "Divine Orb", cost: 9000},
	}
	v := ritualValue(cells, g, costs, 5000, specialSnap(), "exalted")
	if v.Kind != ritualKind || v.Tribute != 5000 || len(v.Slots) != 5 || v.Grid != g {
		t.Fatalf("%+v", v)
	}
	byX := map[int]stashSlot{}
	for _, s := range v.Slots {
		byX[s.X] = s
	}
	omen, divine, essence, named, deferred := byX[100], byX[170], byX[240], byX[310], byX[450]
	if omen.Rank != 1 || omen.Cost != 1000 || math.Abs(omen.PerTribute-5) > 1e-9 {
		t.Errorf("omen %+v", omen)
	}
	if divine.Rank != 2 || divine.Cost != 4000 {
		t.Errorf("divine %+v", divine)
	}
	// The cell the icons did not name takes the tooltip's name and cost:
	// 50 per 2000 tribute, 2.5 per 100: tied with the Divine, after it.
	if named.Name != "Omen of Light" || named.Cost != 2000 || named.Rank != 3 {
		t.Errorf("tooltip-named %+v", named)
	}
	if essence.Rank != 4 || essence.Cost != 0 || essence.Value != 1.5 {
		t.Errorf("essence %+v", essence)
	}
	if deferred.DeferRank != 1 || deferred.Rank != 0 || deferred.Count != 2 || deferred.Value != 200 {
		t.Errorf("deferred %+v", deferred)
	}
	if v.Unknown != 0 || math.Abs(v.Total-401.5) > 1e-9 {
		t.Errorf("unknown %d total %v", v.Unknown, v.Total)
	}
}

func TestRitualCostsForgetAnotherWindow(t *testing.T) {
	var r ritualState
	now := time.Unix(1000, 0)
	g := invscan.Grid{X: 100, Y: 200, Cell: 70}
	r.costsFor(g, now)[[2]int{1, 1}] = ritualCost{name: "Divine Orb", cost: 10}
	if len(r.costsFor(g, now.Add(time.Minute))) != 1 {
		t.Fatal("costs of the same window forgotten")
	}
	moved := g
	moved.X += 70
	if len(r.costsFor(moved, now.Add(2*time.Minute))) != 0 {
		t.Fatal("costs kept for a grid elsewhere")
	}
	r.costsFor(moved, now)[[2]int{0, 0}] = ritualCost{cost: 1}
	if len(r.costsFor(moved, now.Add(ritualCostsFor+time.Second))) != 0 {
		t.Fatal("costs kept past their time")
	}
}

func TestRitualHotkeyDefault(t *testing.T) {
	if overlay.DefaultSettings().RitualHotkey != "Alt+R" {
		t.Fatal("no default Ritual shortcut")
	}
}
