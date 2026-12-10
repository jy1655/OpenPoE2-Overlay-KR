package overlay

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

var ritualNames = []string{"Divine Orb", "Omen of Light", "Exalted Orb", "신성한 오브", "빛의 징조", "엑잘티드 오브"}

func TestParseRitualTooltipEnglish(t *testing.T) {
	// The pointer on an item at (500, 600); its tooltip opens above it.
	lines := []OcrLine{
		{Text: "OMEN OF LIGHT", X: 420, Y: 380, W: 160, H: 18},
		{Text: "Stack Size: 1/10", X: 430, Y: 410, W: 140, H: 14},
		{Text: "Cost: 1,250 Tribute", X: 430, Y: 520, W: 150, H: 14},
		{Text: "Defer cost: 300 Tribute", X: 430, Y: 540, W: 170, H: 14},
		// Another title far from the pointer: the window's other text.
		{Text: "Exalted Orb", X: 1500, Y: 100, W: 100, H: 14},
	}
	tip, ok := ParseRitualTooltip(lines, 500, 600, ritualNames)
	if !ok || tip.Name != "Omen of Light" || tip.Cost != 1250 || tip.Defer != 300 {
		t.Fatalf("%+v %v", tip, ok)
	}
}

func TestParseRitualTooltipKorean(t *testing.T) {
	// The Korean recognizer puts spaces between syllables now and then.
	lines := []OcrLine{
		{Text: "신 성 한 오브", X: 420, Y: 380, W: 120, H: 18},
		{Text: "공물 점수 비용: 2 400", X: 420, Y: 470, W: 160, H: 14},
		{Text: "보류 비용: 공물 점수 600", X: 420, Y: 490, W: 170, H: 14},
	}
	tip, ok := ParseRitualTooltip(lines, 480, 560, ritualNames)
	if !ok || tip.Name != "신성한 오브" || tip.Cost != 2400 || tip.Defer != 600 {
		t.Fatalf("%+v %v", tip, ok)
	}
	if _, ok := ParseRitualTooltip([]OcrLine{{Text: "의식 제단", X: 1, Y: 1, W: 50, H: 14}}, 0, 0, ritualNames); ok {
		t.Fatal("a line naming no item made a tooltip")
	}
}

func TestParseRitualTooltipIgnoresFarCostLines(t *testing.T) {
	lines := []OcrLine{
		{Text: "DIVINE ORB", X: 420, Y: 380, W: 120, H: 18},
		// The tribute at hand, under the grid far below: not the item's cost.
		{Text: "Tribute: 5000", X: 400, Y: 1300, W: 120, H: 14},
	}
	tip, ok := ParseRitualTooltip(lines, 480, 420, ritualNames)
	if !ok || tip.Cost != 0 {
		t.Fatalf("%+v", tip)
	}
}

func TestParseRitualTribute(t *testing.T) {
	lines := []OcrLine{
		{Text: "Cost: 900 Tribute", X: 500, Y: 300, W: 120, H: 14}, // a tooltip over the grid
		{Text: "Tribute 3.480", X: 520, Y: 1120, W: 120, H: 14},
	}
	if got := ParseRitualTribute(lines, 400, 1240, 1060); got != 3480 {
		t.Fatalf("tribute %d", got)
	}
	ko := []OcrLine{{Text: "공 물 점 수 1,020", X: 600, Y: 1100, W: 120, H: 14}}
	if got := ParseRitualTribute(ko, 400, 1240, 1060); got != 1020 {
		t.Fatalf("korean tribute %d", got)
	}
	if got := ParseRitualTribute(nil, 400, 1240, 1060); got != -1 {
		t.Fatalf("nothing read: %d", got)
	}
	// The caller's lines keep their order.
	if lines[0].Y != 300 {
		t.Fatal("lines reordered")
	}
}

func TestLineNumber(t *testing.T) {
	for text, want := range map[string]int{"Cost: 1,250 Tribute": 1250, "공물 점수 600": 600, "none": -1, "12 345": 12345, "7": 7} {
		if got := lineNumber(text); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
}

func TestRankRitual(t *testing.T) {
	items := []RitualItem{
		{ValueEx: 100, Cost: 1000}, // 10 per 100 tribute
		{ValueEx: 30, Cost: 100},   // 30 per 100: best buy
		{ValueEx: 500, Cost: 9000}, // more than at hand: defer
		{ValueEx: 80},              // cost not read: after the known ones
		{ValueEx: 0, Cost: 50},     // no price: no rank
		{ValueEx: 200, Cost: 6000}, // defer, second by worth
		{ValueEx: 120},             // unknown cost, worth more than 80
	}
	r := RankRitual(items, 5000)
	wantRank := []int{2, 1, 0, 4, 0, 0, 3}
	wantDefer := []int{0, 0, 1, 0, 0, 2, 0}
	for i := range items {
		if r[i].Rank != wantRank[i] || r[i].DeferRank != wantDefer[i] {
			t.Errorf("item %d: rank %d defer %d, want %d %d", i, r[i].Rank, r[i].DeferRank, wantRank[i], wantDefer[i])
		}
	}
	if math.Abs(r[1].PerTribute-30) > 1e-9 || r[3].PerTribute != 0 {
		t.Errorf("per tribute %+v", r)
	}
	// Tribute not read: nothing is deferred.
	for i, rr := range RankRitual(items, -1) {
		if rr.DeferRank != 0 || items[i].ValueEx > 0 && rr.Rank == 0 {
			t.Errorf("item %d without tribute: %+v", i, rr)
		}
	}
}

func TestRitualHotkeyForOlderSettings(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) Settings {
		path := filepath.Join(dir, "overlay.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return LoadSettings(path)
	}
	if s := write(`{"hotkey":"Alt+E"}`); s.RitualHotkey != "Alt+R" {
		t.Fatalf("older file: %q", s.RitualHotkey)
	}
	// A player who gave Alt+R to a chat command keeps it.
	if s := write(`{"hotkey":"Alt+E","chat_commands":[{"hotkey":"Alt+R","text":"/hideout"}]}`); s.RitualHotkey != "" || s.DistinctHotkeys() != nil {
		t.Fatalf("taken key: %q", s.RitualHotkey)
	}
	// One cleared on purpose stays cleared.
	if s := write(`{"hotkey":"Alt+E","ritual_hotkey":""}`); s.RitualHotkey != "" {
		t.Fatalf("cleared key: %q", s.RitualHotkey)
	}
}
