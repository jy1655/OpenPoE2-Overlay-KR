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

// The area's name stays large over the middle of the screen for a while
// after entering, right above the window when the inventory is closed: the
// window's own title is the one that counts, not that banner.
func TestFindWellOfSoulsUnderTheAreaBanner(t *testing.T) {
	lines := append([]OcrLine{
		{Text: "The Well of Souls", X: 1677, Y: 142, W: 486, H: 56},
		{Text: "Don't stare into the Abyss", X: 1805, Y: 203, W: 230, H: 22},
	}, wellLines...)
	panel, ok := FindWellOfSouls(lines, 3840)
	if !ok || len(panel.Options) != 3 || panel.Options[0].Text != "+7 TO STRENGTH" {
		t.Fatalf("panel = %+v, %v", panel, ok)
	}
}

// The window in German, as read at 4K: the title loses its first word and
// its last letters in the frame, and sits off the middle for it.
func TestFindWellOfSoulsInGerman(t *testing.T) {
	lines := []OcrLine{
		{Text: "Der Brunnen der Seelen", X: 2101, Y: 205, W: 317, H: 25}, // minimap label
		{Text: "BRUNNEN DER SEELEF-U", X: 1165, Y: 438, W: 236, H: 18},
		{Text: "ZAUBERFERTIGKEITEN HABEN 11% VERGRÖSSERTEN", X: 852, Y: 1026, W: 803, H: 28},
		{Text: "WIRKUNGSBEREICH", X: 1100, Y: 1070, W: 308, H: 28},
		{Text: "+12 ZU INTELLIGENZ", X: 1096, Y: 1211, W: 321, H: 28},
		{Text: "BESTÄTIGEN", X: 1165, Y: 1509, W: 179, H: 28},
	}
	panel, ok := FindWellOfSouls(lines, 3840)
	if !ok || panel.Reveal || len(panel.Options) != 2 {
		t.Fatalf("panel = %+v, %v", panel, ok)
	}
	if panel.Options[0].Text != "ZAUBERFERTIGKEITEN HABEN 11% VERGRÖSSERTEN\nWIRKUNGSBEREICH" {
		t.Fatalf("options = %+v", panel.Options)
	}
	// The panel's right edge is where it is in English: 521 pixels from the
	// window's middle (the button's) at 4K.
	if want := 1254.5 + 521; panel.Right < want-8 || panel.Right > want+8 {
		t.Errorf("right edge = %.0f, want about %.0f", panel.Right, want)
	}
	reveal := []OcrLine{{Text: "LE PUITS DES ÂMES", X: 1109, Y: 426, W: 294, H: 37}, {Text: "RÉVÉLER", X: 1194, Y: 1507, W: 125, H: 30}}
	if panel, ok := FindWellOfSouls(reveal, 3840); !ok || !panel.Reveal {
		t.Fatalf("French, before revealing = %+v, %v", panel, ok)
	}
}

// An underline below a word is painted over; the letters stay.
func TestEraseUnderlines(t *testing.T) {
	const w, h = 200, 60
	pix := make([]byte, w*h*4)
	set := func(x, y int) { copy(pix[(y*w+x)*4:], []byte{200, 220, 220, 255}) }
	// A "letter": a block 10 wide in the line's box (y 10..40), and the bar
	// of a T at its top, 20 wide.
	for y := 10; y < 40; y++ {
		for x := 30; x < 40; x++ {
			set(x, y)
		}
	}
	for x := 60; x < 80; x++ {
		set(x, 10)
		set(x, 11)
	}
	// The underline: 3 rows, 120 wide, at the box's foot.
	for y := 37; y < 40; y++ {
		for x := 20; x < 140; x++ {
			set(x, y)
		}
	}
	eraseUnderlines(pix, w, []OcrLine{{X: 20, Y: 10, W: 120, H: 30}})
	lit := func(x, y int) bool { return pix[(y*w+x)*4+1] > 100 }
	if lit(100, 38) || lit(21, 37) || lit(139, 39) {
		t.Error("the underline is still there")
	}
	if !lit(35, 20) || !lit(70, 10) {
		t.Error("a letter was painted over")
	}
}

// The window in Traditional Chinese as read at 4K: the Confirm button's
// text is not read. A line at the button's place stands in for it, in the
// middle of the modifiers and not of the title, which was read in part.
func TestWellButtonAt(t *testing.T) {
	lines := []OcrLine{
		{Text: "靈 魂 之 井 “ 0 ．", X: 1166, Y: 416, W: 352, H: 54},
		{Text: "法 術 技 能 增 加 11 ％ 範 圍 效 果", X: 1034, Y: 1048, W: 444, H: 35},
		{Text: "+ 12 點 智 慧", X: 1170, Y: 1211, W: 172, H: 34},
		{Text: "法 術 暴 擊 時 ， 破 壞 等 同 於 17 ％ 造 成 的 物 理 傷 害 的 護 甲", X: 830, Y: 1372, W: 848, H: 35},
		{Text: "493/1.525", X: 295, Y: 1593, W: 136, H: 36},
	}
	if _, ok := FindWellOfSouls(lines, 3840); ok {
		t.Fatal("found without a button")
	}
	title, ok := wellTitle(lines)
	if !ok || title.Y != 416 {
		t.Fatalf("title = %+v, %v", title, ok)
	}
	button, ok := wellButtonAt(lines, title, 3840, 2160)
	if !ok {
		t.Fatal("no stand-in button")
	}
	if cx, cy := button.X+button.W/2, button.Y+button.H/2; cx < 1250 || cx > 1260 || cy < 1510 || cy > 1535 {
		t.Errorf("stand-in button at %.0f,%.0f, want about 1255,1522", cx, cy)
	}
	panel, ok := FindWellOfSouls(append(lines, button), 3840)
	if !ok || panel.Reveal || len(panel.Options) != 3 {
		t.Fatalf("panel = %+v, %v", panel, ok)
	}
	if want := 1255.0 + 521; panel.Right < want-10 || panel.Right > want+10 {
		t.Errorf("right edge = %.0f, want about %.0f", panel.Right, want)
	}
	// A title with nothing under it is no window.
	if _, ok := wellButtonAt(lines[:1], title, 3840, 2160); ok {
		t.Error("a stand-in button under a bare title")
	}
}

func TestScaleBGRA(t *testing.T) {
	pix := make([]byte, 4*2*4)
	for i := range pix {
		pix[i] = 100
	}
	out, w, h := scaleBGRA(pix, 4, 1.5)
	if w != 6 || h != 3 || len(out) != 6*3*4 || out[0] != 100 || out[len(out)-1] != 100 {
		t.Fatalf("scaled to %dx%d, %d bytes, corners %d %d", w, h, len(out), out[0], out[len(out)-1])
	}
}
