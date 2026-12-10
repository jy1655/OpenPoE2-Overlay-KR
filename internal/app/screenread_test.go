package app

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
	"time"

	"poe2filter/internal/engine"
	"poe2filter/internal/invscan"
	"poe2filter/internal/lootlog"
	"poe2filter/internal/overlay"
	"poe2filter/internal/testfixture"
)

// storedScreen crops a client-local image using the same physical coordinates
// as the Windows adapter. A negative origin exercises secondary monitors.
type storedScreen struct {
	pixels    *image.RGBA
	origin    image.Point
	hwnd      uintptr
	home      bool
	onCapture func(image.Rectangle) error
	calls     int
}

func (s *storedScreen) client() (image.Rectangle, bool) { return s.pixels.Bounds().Add(s.origin), true }
func (s *storedScreen) foregroundGame() uintptr         { return s.hwnd }
func (s *storedScreen) atHome(uintptr) bool             { return s.home }
func (s *storedScreen) cursor() (int, int, bool)        { return s.origin.X, s.origin.Y, true }
func (*storedScreen) moveCursor(int, int) bool          { return true }
func (*storedScreen) mouseDown() bool                   { return false }
func (s *storedScreen) capture(area image.Rectangle) (*image.RGBA, error) {
	s.calls++
	if s.onCapture != nil {
		if err := s.onCapture(area); err != nil {
			return nil, err
		}
	}
	img := image.NewRGBA(image.Rectangle{Max: area.Size()})
	draw.Draw(img, img.Bounds(), s.pixels, area.Min.Sub(s.origin), draw.Src)
	return img, nil
}
func syntheticClient(w, h int) *storedScreen {
	return &storedScreen{pixels: image.NewRGBA(image.Rect(0, 0, w, h)), origin: image.Pt(-3000, 80), hwnd: 1, home: true}
}
func TestScreenReadExclusion(t *testing.T) {
	for _, failure := range []string{"error", "panic", "success"} {
		t.Run(failure, func(t *testing.T) {
			s := testBoxes("loot", "stash")
			src := syntheticClient(100, 100)
			s.screen.source = src
			client, _ := src.client()
			for _, b := range s.boxes {
				b.show(client)
			}
			src.onCapture = func(r image.Rectangle) error {
				for _, b := range s.boxes {
					if b.window.visible() {
						t.Fatal("Box still visible during capture")
					}
				}
				switch failure {
				case "error":
					return errors.New("capture failed")
				case "panic":
					panic("capture panic")
				}
				return nil
			}
			func() {
				frame, err := s.beginRead(&s.screen.inventory, readOptions{})
				if err != nil {
					t.Fatal(err)
				}
				defer frame.close()
				defer func() {
					p := recover()
					if failure == "panic" && p != "capture panic" || failure != "panic" && p != nil {
						t.Fatalf("panic %v", p)
					}
				}()
				_, err = frame.picture(client, nil)
				if (err != nil) != (failure == "error") {
					t.Fatal(err)
				}
			}()
			for _, b := range s.boxes {
				if !b.window.visible() {
					t.Fatal("Box failed to restore")
				}
			}
			if s.screen.inventory.busy.Load() {
				t.Fatal("reader held after capture")
			}
		})
	}
}
func TestScreenReadAdmission(t *testing.T) {
	src := syntheticClient(12, 12)
	s := AppService{}
	s.screen.source = src
	o := readOptions{foreground: true, atHome: func() bool { return src.home }, interval: time.Hour}
	src.hwnd = 0
	if _, err := s.beginRead(&s.screen.auto, o); err != errReadSkipped {
		t.Fatal(err)
	}
	src.hwnd = 1
	src.home = false
	if _, err := s.beginRead(&s.screen.auto, o); err != errReadSkipped {
		t.Fatal(err)
	}
	src.home = true
	f, err := s.beginRead(&s.screen.auto, o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.beginRead(&s.screen.auto, readOptions{}); err != errReadSkipped {
		t.Fatal("busy reader admitted")
	}
	other, err := s.beginRead(&s.screen.feedback, o)
	if err != nil {
		t.Fatal(err)
	}
	other.close()
	f.close()
	if _, err := s.beginRead(&s.screen.auto, o); err != errReadSkipped {
		t.Fatal("interval ignored")
	}
}
func TestScreenInventoryRegions(t *testing.T) {
	for _, size := range []image.Point{{1920, 1080}, {2560, 1440}, {3840, 2160}, {3440, 1440}} {
		src := syntheticClient(size.X, size.Y)
		s := AppService{}
		s.screen.source = src
		f, err := s.beginRead(&s.screen.auto, readOptions{})
		if err != nil {
			t.Fatal(err)
		}
		g := invscan.InventoryGuess(size.X, size.Y)
		area, local := inventoryReadArea(f.client)
		point := g.Rect(2, 1).Min.Add(image.Pt(3, 3))
		src.pixels.Set(point.X, point.Y, color.White)
		img, err := f.picture(area, nil)
		f.close()
		if err != nil {
			t.Fatal(size, err)
		}
		p := point.Add(src.origin).Sub(area.Min)
		if img.RGBAAt(p.X, p.Y).R != 255 || !p.In(local.Rect(2, 1)) {
			t.Fatal(size, area, local)
		}
		geo := inventoryGeometryFor(f.client)
		if geo.title != (image.Pt(size.X-int(0.32*float64(size.Y)), int(.065*float64(size.Y))).Add(src.origin)) || geo.scale != float64(size.Y)/2160 {
			t.Fatal(size, geo)
		}
	}
}
func featureScreen(t *testing.T) (*AppService, *storedScreen) {
	t.Helper()
	s := newAppService(Meta{DataDir: t.TempDir()})
	s.eng = &engine.Engine{}
	s.boxes = testBoxes("stash", "loot").boxes
	src := syntheticClient(1920, 1080)
	s.screen.source = src
	s.invScan.icons = []invscan.Icon{{Key: "orb", Entries: []invscan.Entry{{Name: "Exalted Orb"}}, Image: testfixture.Icon(54, color.NRGBA{200, 90, 70, 255}, 3)}}
	s.invScan.matchers = map[int]*invscan.Matcher{}
	s.settings.value.Enabled = true
	s.settings.value.LootGold = false
	s.settings.value.LootExp = false
	s.loot.lootLog.Place(lootlog.Area{ID: "hideout", Rest: true})
	return s, src
}
func TestScreenStash(t *testing.T) {
	s, src := featureScreen(t)
	g := invscan.StashGuess(1080, 24)
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	s.stashFeature.scanStash(true)
	if v := s.stashFeature.GetStashView(); v.Grid.Cols != 24 || src.calls != 1 {
		t.Fatalf("view %+v captures %d", v, src.calls)
	}
}
func TestScreenSpecialStash(t *testing.T) {
	s, src := featureScreen(t)
	for _, tab := range invscan.SpecialCandidates(1920, 1080) {
		if tab.Kind != "orbs" || tab.Placement != "keyboard" {
			continue
		}
		s.invScan.icons = nil
		for _, slot := range tab.Slots {
			names := slot.Names()
			if len(names) == 0 {
				continue
			}
			r := slot.Rect
			icon := testfixture.Icon(r.Dx(), color.NRGBA{180, 120, 80, 255}, 3)
			draw.Draw(src.pixels, r, image.NewUniform(color.RGBA{14, 14, 55, 255}), image.Point{}, draw.Src)
			draw.Draw(src.pixels, r, icon, image.Point{}, draw.Over)
			s.invScan.icons = append(s.invScan.icons, invscan.Icon{Key: names[0], Entries: []invscan.Entry{{Name: names[0]}}, Image: icon})
			if len(s.invScan.icons) == 8 {
				break
			}
		}
		break
	}
	s.stashFeature.scanStash(true)
	v := s.stashFeature.GetStashView()
	if v.Kind != "orbs" || src.calls != 2 {
		t.Fatalf("view %+v captures %d", v, src.calls)
	}
}
func TestScreenRitual(t *testing.T) {
	s, src := featureScreen(t)
	draw.Draw(src.pixels, src.pixels.Bounds(), image.NewUniform(color.RGBA{60, 50, 40, 255}), image.Point{}, draw.Src)
	g := invscan.Grid{X: 700, Y: invscan.RitualTops(1080)[0], Cell: 70.18 / 1440 * 1080, Cols: invscan.RitualCols, Rows: invscan.RitualRows}
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	s.invScan.icons = nil
	s.invScan.loading = true // Grid recognized, icons still loading.
	bounds, _ := src.client()
	box := s.boxes["stash"]
	box.show(bounds)
	src.onCapture = func(image.Rectangle) error {
		if box.window.visible() {
			t.Error("ritual captured a visible stash Box")
		}
		return nil
	}

	v, c := s.readRitual(s.settings.value, time.Now())
	want, _ := src.client()
	if !box.window.visible() || v.Message != "loading" || c != want {
		t.Fatal(v, c)
	}
}
func TestScreenManualInventory(t *testing.T) {
	s, src := featureScreen(t)
	g := invscan.InventoryGuess(1920, 1080)
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	f, err := s.beginRead(&s.screen.inventory, readOptions{foreground: true})
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	v := s.readInventory(f)
	if v.Message != "" || !v.Base || src.calls != 1 {
		t.Fatal(v, src.calls)
	}
}
func TestScreenAutoInventoryAndLootBox(t *testing.T) {
	s, src := featureScreen(t)
	s.settings.value.InventoryScan = overlay.ScanAuto
	g := invscan.InventoryGuess(1920, 1080)
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	for range 3 {
		if wait := s.autoScanTick(); wait != autoPollOpen {
			t.Fatal(wait)
		}
	}
	if v := s.loot.GetLootStatus(); v.Phase != LootBased || v.BaseAt == 0 || src.calls != 3 {
		t.Fatal(v, src.calls)
	}
}
func TestScreenCampaign(t *testing.T) {
	s, src := featureScreen(t)
	g := invscan.InventoryGuess(1920, 1080)
	testfixture.Grid(src.pixels, g.Cols, g.Rows, g.Rect)
	r, ok := (screenPanels{s}).panelsOpen(panelKinds{})
	if !ok || !r.inventory {
		t.Fatal(r, ok)
	}
}
func TestScreenFeedback(t *testing.T) {
	s, src := featureScreen(t)
	src.hwnd = 0
	src.pixels.Set(20, 30, color.White)
	result, err := s.feedback.SaveGameScreenshot()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(result.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.At(20, 30).RGBA()
	if r != 65535 || img.Bounds() != src.pixels.Bounds() {
		t.Fatal("PNG differs from client")
	}
}
