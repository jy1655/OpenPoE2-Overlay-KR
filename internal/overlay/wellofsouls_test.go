package overlay

import "testing"

// Lines as read at 4K with the inventory closed (0.5 league).
var wellLines = []OcrLine{
	{Text: "The Well of Souls", X: 3630, Y: 225, W: 250, H: 30}, // minimap label
	{Text: "THE WELL OF SOULS", X: 1770, Y: 425, W: 300, H: 40},
	{Text: "+7 TO STRENGTH", X: 1790, Y: 1049, W: 263, H: 31},
	{Text: "+6 TO INTELLIGENCE", X: 1763, Y: 1211, W: 318, H: 29},
	{Text: "31% INCREASED TOTEM PLACEMENT SPEED", X: 1585, Y: 1374, W: 675, H: 31},
	{Text: "CONFIRM", X: 1840, Y: 1505, W: 160, H: 30},
	{Text: "Mana 7.304/7.304", X: 3430, Y: 1640, W: 300, H: 30},
}

func TestFindWellOfSouls(t *testing.T) {
	panel, ok := FindWellOfSouls(wellLines, 3840)
	if !ok || panel.Reveal || len(panel.Options) != 3 {
		t.Fatalf("panel = %+v, %v", panel, ok)
	}
	if panel.Options[2].Text != "31% INCREASED TOTEM PLACEMENT SPEED" || panel.Options[0].Y != 1049 {
		t.Fatalf("options = %+v", panel.Options)
	}
}

func TestFindWellOfSoulsNeedsItsButton(t *testing.T) {
	// The minimap's label alone is not the window.
	if _, ok := FindWellOfSouls(wellLines[:1], 3840); ok {
		t.Fatal("minimap label taken for the window")
	}
	reveal := []OcrLine{wellLines[1], {Text: "REVEAL", X: 1850, Y: 1505, W: 140, H: 30}}
	if panel, ok := FindWellOfSouls(reveal, 3840); !ok || !panel.Reveal {
		t.Fatalf("before revealing = %+v, %v", panel, ok)
	}
}

// A hybrid modifier's two lines, and a line the recognizer split in two,
// are one option each.
func TestWellOptionsGroupLines(t *testing.T) {
	lines := []OcrLine{
		wellLines[1],
		{Text: "(6-13)% INCREASED EVASION RATING", X: 1650, Y: 1040, W: 540, H: 30},
		{Text: "+9 TO MAXIMUM LIFE", X: 1760, Y: 1076, W: 320, H: 30},
		{Text: "+6 TO", X: 1763, Y: 1211, W: 90, H: 29},
		{Text: "INTELLIGENCE", X: 1860, Y: 1212, W: 220, H: 29},
		wellLines[5],
	}
	panel, ok := FindWellOfSouls(lines, 3840)
	if !ok || len(panel.Options) != 2 {
		t.Fatalf("panel = %+v, %v", panel, ok)
	}
	if panel.Options[0].Text != "(6-13)% INCREASED EVASION RATING\n+9 TO MAXIMUM LIFE" || panel.Options[1].Text != "+6 TO\nINTELLIGENCE" {
		t.Fatalf("options = %q / %q", panel.Options[0].Text, panel.Options[1].Text)
	}
}
