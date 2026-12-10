package app

// Add a Box with one definition below, one view-to-component mapping in
// frontend/src/views.ts, and its feature code. Settings accessors address the
// existing fields directly so older versions can still read saved positions.

import (
	"image"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"poe2filter/internal/overlay"
)

type boxStyle int

const (
	clickThrough boxStyle = iota
	interactive
	focused
)

// Speedrun refreshes with its clock. Whispers follow focus and card updates.
type boxRefresh uint8

const (
	onFocus boxRefresh = 1 << iota
	afterDrag
)

type boxDefinition struct {
	name, view, title string
	width, height     int
	style             boxStyle
	grip, overGame    bool
	position          func(*overlay.Settings) overlay.BoxPosition
	refresh           boxRefresh
	sync              func(*AppService)
}

// These Boxes are positioned by the game client, detected cells, or the pointer.
func contextualPosition(*overlay.Settings) overlay.BoxPosition { return overlay.BoxPosition{} }
func whisperPosition(s *overlay.Settings) overlay.BoxPosition {
	return overlay.BoxPosition{Corner: &s.TradeWhispers.Corner}
}

func boxDefinitions() []boxDefinition {
	return []boxDefinition{
		{"labels", "expedition", "Expedition", 800, 600, clickThrough, false, true, contextualPosition, 0, nil},
		{"earnings", "earnings", "Earnings", earningsWidth, earningsHeight, clickThrough, true, true, (*overlay.Settings).EarningsPosition, onFocus | afterDrag, (*AppService).syncEarningsOverlay},
		{"expedition", "expstrip", "Expedition", expeditionStripNameWidth, expeditionStripMaxHeight, clickThrough, true, true, (*overlay.Settings).ExpeditionPosition, onFocus | afterDrag, (*AppService).syncExpeditionStrip},
		{"inventory", "invscan", "Inventory", 800, 600, clickThrough, false, true, contextualPosition, 0, nil},
		{"stash", "stash", "Stash", 800, 600, clickThrough, false, false, contextualPosition, 0, nil},
		{"sale-cell", "sale-cell", "", 40, 40, clickThrough, false, false, contextualPosition, 0, nil},
		{"loot", "lootbox", "Map loot", lootBoxWidth, lootBoxMaxHeight, clickThrough, true, true, (*overlay.Settings).LootPosition, onFocus | afterDrag, (*AppService).syncLootBox},
		{"campaign", "campaignbox", "Campaign", campaignBoxWidth, campaignBoxHeight, clickThrough, true, true, (*overlay.Settings).CampaignPosition, onFocus | afterDrag, (*AppService).syncCampaignBox},
		{"speedrun", "speedrunbox", "Speedrun", speedrunBoxWidth, speedrunBoxHeight, clickThrough, true, true, (*overlay.Settings).SpeedrunPosition, afterDrag, (*AppService).syncSpeedrunBox},
		{"sheet", "cheatsheet", "Cheat sheet", sheetWidth, sheetHeight, clickThrough, true, true, (*overlay.Settings).SheetPosition, onFocus | afterDrag, (*AppService).syncCheatSheet},
		{"whispers", "tradewhispers", "Whispers", tradeWhisperWidth, tradeWhisperCardH, interactive, false, true, whisperPosition, onFocus, (*AppService).syncTradeWhisperPanel},
		{"links", "quicklinks", "", 310, 440, focused, false, false, contextualPosition, 0, nil},
	}
}

type gameBox struct {
	def                          boxDefinition
	window                       boxWindow
	grip                         *gameBox
	client                       func() (image.Rectangle, bool)
	placing                      atomic.Bool
	mu                           sync.Mutex
	reads                        map[*image.Rectangle]struct{}
	excluded, suppressed, wanted bool
	at                           image.Rectangle
}

func (b *gameBox) isPlacing() bool { return b != nil && b.placing.Load() }
func (b *gameBox) IsVisible() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.visible()
}
func (b *gameBox) visible() bool {
	if b.suppressed {
		return b.wanted
	}
	return b.window.visible()
}
func (b *gameBox) show(r image.Rectangle) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.at, b.wanted = r, true
	if b.prepareDisplay(r) {
		b.window.display(r, !b.isPlacing())
	}
}

func (b *gameBox) Hide() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.wanted = false
	b.window.hide()
}

func (b *gameBox) dragTo(r image.Rectangle) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.visible() {
		return
	}
	b.at = r
	if b.prepareDisplay(r) {
		b.window.moveDrag(r)
	}
}

// A Box may appear or move into a read already in progress.
func (b *gameBox) prepareDisplay(at image.Rectangle) bool {
	if b.suppressed || b.excluded {
		return !b.suppressed
	}
	for area := range b.reads {
		if area.Empty() || at.Empty() || at.Overlaps(*area) {
			b.excluded = b.window.exclude(true)
			if !b.excluded {
				b.suppressed = true
				if b.window.visible() {
					b.window.hide()
				}
			}
			break
		}
	}
	return !b.suppressed
}
func (b *gameBox) bounds() (image.Rectangle, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.suppressed {
		return b.at, !b.at.Empty()
	}
	return b.window.bounds()
}
func (b *gameBox) beginPlacement(rect func(image.Rectangle) image.Rectangle) bool {
	if b == nil {
		return false
	}
	client, ok := b.client()
	if !ok {
		return false
	}
	b.placing.Store(true)
	b.window.mouseThrough(false)
	b.show(rect(client))
	return true
}
func (s *AppService) finishPlacement(name string, save, hideAfter bool) bool {
	b := s.boxes[name]
	if !b.isPlacing() {
		return false
	}
	if save {
		s.keepBoxPlace(b)
	}
	b.window.mouseThrough(true)
	b.placing.Store(false)
	if hideAfter {
		b.Hide()
	}
	return true
}
func (b *gameBox) savePosition(st *overlay.Settings) bool {
	r, ok := b.bounds()
	client, game := b.client()
	if !ok || !game || client.Empty() {
		return false
	}
	pos := b.def.position(st)
	*pos.Corner = overlay.EarningsCustom
	*pos.X = float64(r.Min.X-client.Min.X) / float64(client.Dx())
	*pos.Y = float64(r.Min.Y-client.Min.Y) / float64(client.Dy())
	return true
}
func (s *AppService) keepBoxPlace(b *gameBox) {
	next := s.GetOverlaySettings()
	if !b.savePosition(&next) {
		return
	}
	if _, err := s.SaveOverlaySettings(next); err != nil {
		log.Printf("%s box: save place: %v", b.def.name, err)
	}
}
func (s *AppService) toggleLinksBox() {
	b := s.boxes["links"]
	if b.IsVisible() {
		b.Hide()
	} else {
		b.show(image.Rectangle{})
	}
}
func (s *AppService) confineLabels() {
	if b := s.boxes["labels"]; b != nil {
		overlay.Confine(b.window.id())
	}
}
func (s *AppService) followBoxFocus(active bool, hwnd uintptr) {
	s.boxesShown.Store(active || s.overGame(hwnd))
	s.syncBoxes(onFocus)
}
func (s *AppService) overGame(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	if s.overlayWindow != nil && uintptr(s.overlayWindow.NativeWindow()) == hwnd {
		return true
	}
	for _, b := range s.boxes {
		if b.def.overGame && b.window.id() == hwnd || b.grip != nil && b.grip.window.id() == hwnd {
			return true
		}
	}
	return false
}
func (s *AppService) syncBoxes(when boxRefresh) {
	for _, def := range boxDefinitions() {
		if b := s.boxes[def.name]; b != nil && def.refresh&when != 0 {
			def.sync(s)
		}
	}
}

// boxesOutOfRead excludes intersecting Boxes and grips until the returned
// function runs. Nested reads share the exclusion. On older Windows the
// window is hidden and its latest requested position and visibility restored.
func (s *AppService) boxesOutOfRead(area image.Rectangle) func() {
	var held []*gameBox
	for _, b := range s.boxes {
		for _, w := range []*gameBox{b, b.grip} {
			if w == nil {
				continue
			}
			w.startRead(&area)
			held = append(held, w)
		}
	}
	return sync.OnceFunc(func() {
		for _, w := range held {
			w.endRead(&area)
		}
	})
}
func (b *gameBox) startRead(area *image.Rectangle) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.reads == nil {
		b.reads = make(map[*image.Rectangle]struct{})
	}
	b.reads[area] = struct{}{}
	if b.suppressed || b.excluded || !b.window.visible() {
		return
	}
	at, ok := b.window.bounds()
	if !ok && !area.Empty() {
		return
	}
	b.at, b.wanted = at, true
	b.prepareDisplay(at)
}
func (b *gameBox) endRead(area *image.Rectangle) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.reads, area)
	for remaining := range b.reads {
		if remaining.Empty() || b.at.Empty() || b.at.Overlaps(*remaining) {
			return
		}
	}
	if b.excluded {
		b.window.exclude(false)
		b.excluded = false
	}
	if b.suppressed {
		b.suppressed = false
		if b.wanted {
			b.window.display(b.at, !b.isPlacing())
		}
	}
}

// Stash and ritual use one WebView. Serialize their reads and publication,
// and reserve the display until the active transient view expires.
type sharedStashDisplay struct {
	mu         sync.Mutex
	until      time.Time
	generation uint64
	view       StashView
}

func (d *sharedStashDisplay) reserved(now time.Time) bool { return now.Before(d.until) }
func (d *sharedStashDisplay) release() {
	d.generation++
	d.until = time.Time{}
	d.view = StashView{}
}

func (b *gameBox) rect(client image.Rectangle, st *overlay.Settings, dpi float64, w, h int) image.Rectangle {
	p := b.def.position(st)
	return boxRect(client, *p.Corner, *p.X, *p.Y, dpi, w, h)
}
func (s *AppService) syncBox(name string, enabled func() bool, rect func(image.Rectangle) image.Rectangle) {
	b := s.boxes[name]
	if b == nil {
		return
	}
	defer s.syncGrip(name)
	if b.isPlacing() || s.boxMoving(name) {
		return
	}
	if !s.boxesShown.Load() || !enabled() {
		if b.IsVisible() {
			b.Hide()
		}
		return
	}
	if client, ok := b.client(); ok {
		b.show(rect(client))
	}
}

// boxRect places a box of width × height window pixels like earningsRect.
func boxRect(client image.Rectangle, corner string, fx, fy, dpi float64, width, height int) image.Rectangle {
	w, h := int(float64(width)*dpi), int(float64(height)*dpi)
	margin := int(10 * dpi)
	x, y := client.Min.X+margin, client.Min.Y+margin
	switch corner {
	case overlay.EarningsCustom:
		x = client.Min.X + int(fx*float64(client.Dx()))
		y = client.Min.Y + int(fy*float64(client.Dy()))
		x = min(max(x, client.Min.X), client.Max.X-w)
		y = min(max(y, client.Min.Y), client.Max.Y-h)
	case "top-center":
		x = client.Min.X + (client.Dx()-w)/2
	case "top-right":
		x = client.Max.X - w - margin
	case "bottom-left":
		y = client.Max.Y - h - margin
	case "bottom-right":
		x, y = client.Max.X-w-margin, client.Max.Y-h-margin
	}
	return image.Rect(x, y, x+w, y+h)
}

func (s *AppService) boxDPI() float64 {
	if s.app != nil {
		if screen := s.anchorScreen(); screen != nil && screen.ScaleFactor > 0 {
			return float64(screen.ScaleFactor)
		}
	}
	return 1
}
