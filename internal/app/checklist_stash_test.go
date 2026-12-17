package app

import (
	"path/filepath"
	"testing"
	"time"

	"poe2filter/internal/engine"
	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/testfixture"
)

// pricedFeatureScreen is featureScreen with a price snapshot on disk, so a
// read makes a card rather than the "no prices" notice.
func pricedFeatureScreen(t *testing.T) (*AppService, *storedScreen) {
	t.Helper()
	s, src := featureScreen(t)
	dir := t.TempDir()
	s.eng = engine.New(engine.Options{Dir: dir})
	if err := prices.Save(filepath.Join(dir, "data", "prices.json"), &prices.Snapshot{
		SchemaVersion: prices.SchemaVersion, League: "Standard", GeneratedAt: time.Now(),
		Rates: prices.Rates{DivineEx: 100}, Currency: []prices.CurrencyPrice{{Name: "Exalted Orb", ValueEx: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	return s, src
}

// The stash card (Alt+T) goes away 30 seconds after the read, and nothing
// reads the screen again meanwhile: only the shortcut does.
func TestStashCardHidesAfter30SecondsWithoutAnotherRead(t *testing.T) {
	s, src := pricedFeatureScreen(t)
	g := invscan.StashGuess(1080, 24)
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	read := time.Now()
	s.stashFeature.scanStash()
	box := s.boxes["stash"]
	if v := s.stashFeature.GetStashView(); !box.IsVisible() || src.calls != 1 || v.Message != "" || v.Grid.Cols != 24 {
		t.Fatalf("after the shortcut: visible %v, captures %d, view %+v", box.IsVisible(), src.calls, v)
	}
	s.stashFeature.hideStaleStash(read.Add(29 * time.Second))
	if !box.IsVisible() {
		t.Fatal("the card went before its 30 seconds")
	}
	s.stashFeature.hideStaleStash(read.Add(31 * time.Second))
	if box.IsVisible() {
		t.Fatal("the card stayed past its 30 seconds")
	}
	if src.calls != 1 {
		t.Fatalf("the card's timer read the screen: %d captures", src.calls)
	}
}

// Choosing a whisper card's place marks nothing by itself: the sale cell's
// frame appears on the stash shortcut, on the card's cell, and goes with
// the card.
func TestSaleCellShowsOnlyOnTheStashShortcut(t *testing.T) {
	s, src := featureScreen(t)
	s.boxes["sale-cell"] = testBoxes("sale-cell").boxes["sale-cell"]
	s.settings.value.TradeWhispers.Enabled = true
	g := invscan.StashGuess(1080, 24)
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	cell := s.boxes["sale-cell"]

	id := s.sales.addTradeWhisper(TradeWhisperCard{Buyer: "구매자", Whisper: overlay.TradeWhisper{Item: "별의 반지", Tab: "1", HasPosition: true, X: 2, Y: 3}})
	if err := s.sales.TradeWhisperAction(id, "highlight"); err != nil {
		t.Fatal(err)
	}
	if cell.IsVisible() || src.calls != 0 {
		t.Fatal("choosing the card showed the cell or read the screen")
	}
	read := time.Now()
	s.stashFeature.scanStash()
	if !cell.IsVisible() || src.calls != 1 {
		t.Fatalf("after the shortcut: visible %v, captures %d", cell.IsVisible(), src.calls)
	}
	client, _ := src.client()
	at, _ := cell.window.bounds()
	want := g.Rect(1, 2).Add(client.Min) // left 2, top 3: counted from 1
	if d := at.Min.Sub(want.Min); d.X*d.X+d.Y*d.Y > 9 || at.Dx() < want.Dx()-3 || at.Dx() > want.Dx()+3 {
		t.Fatalf("cell at %v, want about %v", at, want)
	}
	s.stashFeature.hideStaleStash(read.Add(10 * time.Second))
	if !cell.IsVisible() {
		t.Fatal("the cell went while its card is still there")
	}
	if err := s.sales.TradeWhisperAction(id, "close"); err != nil {
		t.Fatal(err)
	}
	s.stashFeature.hideStaleStash(read.Add(11 * time.Second))
	if cell.IsVisible() {
		t.Fatal("the cell stayed after its card was closed")
	}

	// Without a chosen card the shortcut shows no cell.
	s.stashFeature.scanStash()
	if cell.IsVisible() {
		t.Fatal("a cell without a card")
	}
}

// The Ritual prices close on another press of the shortcut, and after 45
// seconds at the latest.
func TestRitualPricesCloseOnTheShortcutAndAfter45Seconds(t *testing.T) {
	if ritualShowFor != 45*time.Second {
		t.Fatalf("Ritual prices show for %v", ritualShowFor)
	}
	s, src := featureScreen(t)
	box := s.boxes["stash"]
	client, _ := src.client()
	shown := time.Now()
	show := func() {
		box.show(client)
		s.stashDisplay.mu.Lock()
		s.stashDisplay.view = StashView{Kind: ritualKind}
		s.stashDisplay.until = shown.Add(ritualShowFor)
		s.stashDisplay.mu.Unlock()
	}
	show()
	s.stashFeature.hideStaleStash(shown.Add(44 * time.Second))
	if !box.IsVisible() || s.stashFeature.GetStashView().Kind != ritualKind {
		t.Fatal("the prices went before 45 seconds")
	}
	s.stashFeature.hideStaleStash(shown.Add(46 * time.Second))
	if box.IsVisible() {
		t.Fatal("the prices stayed past 45 seconds")
	}

	show()
	s.captureRitual()
	if box.IsVisible() || s.stashFeature.GetStashView().Kind == ritualKind || src.calls != 0 {
		t.Fatalf("Alt+R again: visible %v, captures %d", box.IsVisible(), src.calls)
	}
}

// Alt+R with no Ritual window on the screen tells so ("의식 헌정품 창을
// 찾지 못했습니다") instead of pricing anything.
func TestRitualWithoutTheWindowSaysSo(t *testing.T) {
	s, src := featureScreen(t)
	v, c := s.readRitual(s.settings.value, time.Now())
	if want, _ := src.client(); v.Message != "ritualNotFound" || c != want || len(v.Slots) != 0 || src.calls != 1 {
		t.Fatalf("view %+v on %v, captures %d", v, c, src.calls)
	}
}
