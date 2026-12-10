package app

import (
	"poe2filter/internal/invscan"
	"poe2filter/internal/prices"
	"testing"
	"time"
)

func TestStashValue(t *testing.T) {
	snap := &prices.Snapshot{Rates: prices.Rates{DivineEx: 100, ChaosEx: 10}}
	cell := func(name string, n, col int) invscan.Cell {
		return invscan.Cell{Col: col, Result: invscan.Result{Entries: []invscan.Entry{{Name: name}}}, Marks: invscan.Marks{Stack: n}}
	}
	cells := []invscan.Cell{cell("Exalted Orb", 5, 0), cell("Divine Orb", 2, 1), cell("Exalted Orb", 1, 2), {Result: invscan.Result{Icon: -1}}}
	v, ex, rate := stashValue(cells, snap, "chaos", 1)
	if ex != 206 || rate != 10 || v.Total != 20.6 || len(v.Items) != 2 || v.Items[0].Name != "Divine Orb" || v.Items[1].Count != 6 || v.Unknown != 1 || len(v.Marks) != 1 || v.Marks[0].Col != 1 {
		t.Fatalf("%+v", v)
	}
}
func TestStashHistory(t *testing.T) {
	var st stashState
	first := stashKey{"league", 12, 1}
	second := stashKey{"league", 12, 2}
	now := time.Now()
	if st.record(first, now, 10, 1) != nil || st.record(second, now, 80, 1) != nil {
		t.Fatal("first scan showed a delta")
	}
	later := now.Add(time.Second)
	delta := st.record(first, later, 34, 2)
	if delta == nil || *delta != 12 || st.history[first].at != later || st.history[second].ex != 80 {
		t.Fatal("wrong tab history", st.history, delta)
	}
}

func TestStashThrottle(t *testing.T) {
	var st screenReader
	now := time.Unix(1000, 0)
	if !st.due(now, stashInterval, false) || st.due(now.Add(stashInterval-1), stashInterval, false) || !st.due(now.Add(stashInterval), stashInterval, false) || !st.due(now.Add(stashInterval), stashInterval, true) {
		t.Fatal("unexpected scan cadence")
	}
}
