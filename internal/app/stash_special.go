package app

import (
	"image"
	"sort"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// stashSlot is one priced place over the game, in client pixels: a filled
// slot of a special stash tab, or an item of the Ritual window. Value is in
// the view's Unit (0: no price), Count the stack read. For the Ritual
// window Rank and DeferRank order the items (overlay.RankRitual), Cost is
// the tribute read off the item's tooltip (0: not read yet) and PerTribute
// the worth of 100 tribute spent on it, in Unit.
type stashSlot struct {
	X, Y, W, H      int
	Name            string
	Count           int
	Value           float64
	Unsure          bool
	Rank, DeferRank int
	Cost            int
	PerTribute      float64
}

// stashUnit is the unit amounts are shown in and its worth in Exalted.
func stashUnit(snap *prices.Snapshot, unit string) (string, float64) {
	q := overlay.QuoteCurrency(snap, "Exalted Orb")
	switch unit {
	case "divine":
		return "div", q.DivineEx
	case "chaos":
		return "chaos", q.ChaosEx
	}
	return "ex", 1
}

// specialSlotName is the item a read slot holds: the table's, or for a
// free slot (or one the alternatives did not settle) the one its icon
// shows; "" when unknown.
type specialNamer func(slot invscan.SpecialSlotRead) string

// specialValue prices a special tab's filled slots: each slot's worth (its
// stack times one item's), the tab's total, the five items worth most, and
// how many filled slots had no price. Amounts are worked in Exalted and
// shown in the unit, as stashValue does.
func specialValue(read invscan.SpecialRead, snap *prices.Snapshot, unit string, name specialNamer) StashView {
	v := StashView{Kind: read.Kind}
	var rate float64
	v.Unit, rate = stashUnit(snap, unit)
	if snap == nil || rate <= 0 {
		v.Message = "prices"
		return v
	}
	items := map[string]stashItem{}
	total := 0.0
	for _, s := range read.Slots {
		item := name(s)
		slot := stashSlot{X: s.Rect.Min.X, Y: s.Rect.Min.Y, W: s.Rect.Dx(), H: s.Rect.Dy(), Name: item, Count: max(1, s.Stack), Unsure: s.Unsure}
		quote := overlay.QuoteCurrency(snap, item)
		if item == "" || !quote.Found {
			v.Unknown++
			v.Slots = append(v.Slots, slot)
			continue
		}
		ex := quote.ValueEx * float64(slot.Count)
		slot.Value = ex / rate
		total += ex
		it := items[item]
		it.Name = item
		it.Count += slot.Count
		it.Value += slot.Value
		items[item] = it
		v.Slots = append(v.Slots, slot)
	}
	for _, it := range items {
		v.Items = append(v.Items, it)
	}
	sortStashItems(v.Items)
	if len(v.Items) > 5 {
		v.Items = v.Items[:5]
	}
	v.Total = total / rate
	return v
}

// readSpecialTab reads a special stash tab off a capture of the client's
// left part (client pixels from its top-left), with the icons of the
// inventory scan. ok is false when no special tab is there; loading when
// the icons are not ready yet.
func (s *AppService) readSpecialTab(img *image.RGBA, client image.Rectangle, unit string) (view StashView, ok, loading bool) {
	if !s.scanIconsReady() {
		s.ensureScanIcons()
		return StashView{}, false, true
	}
	pic := invscan.FromImage(img, img.Bounds())
	agree := func(cell invscan.Img, side int, names []string) (string, float64) {
		m := s.invScanMatcher(side)
		if m == nil {
			return "", -1
		}
		return m.Agrees(cell, names)
	}
	read, found := invscan.ReadSpecialTab(pic, client.Dx(), client.Dy(), agree)
	if !found {
		return StashView{}, false, false
	}
	snap := s.eng.Prices()
	namer := func(slot invscan.SpecialSlotRead) string {
		if slot.Item != "" {
			return slot.Item
		}
		m := s.invScanMatcher(slot.Rect.Dx())
		if m == nil {
			return ""
		}
		res := m.Classify(pic.Crop(slot.Rect.Inset(-invscan.Pad(float64(slot.Rect.Dx())))))
		if res.Icon < 0 {
			return ""
		}
		e, ok := pricedEntry(invscan.Cell{Result: res, Marks: slot.Marks}, snap)
		if !ok {
			return ""
		}
		return e.Name
	}
	return specialValue(read, snap, unit, namer), true, false
}

// scanIconsReady tells whether the exchange items' icons are loaded.
func (s *AppService) scanIconsReady() bool {
	s.invScan.mu.Lock()
	defer s.invScan.mu.Unlock()
	return len(s.invScan.icons) > 0
}

// sortStashItems orders the card's items by worth, most first.
func sortStashItems(items []stashItem) {
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Value == b.Value {
			return a.Name < b.Name
		}
		return a.Value > b.Value
	})
}
