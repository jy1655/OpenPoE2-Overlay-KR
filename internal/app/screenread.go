package app

import (
	"context"
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"poe2filter/internal/invscan"
	"poe2filter/internal/overlay"
)

// One client snapshot is used for all regions of a feature read. Client and
// capture rectangles are physical screen pixels; returned images start at zero.
type captureSource interface {
	client() (image.Rectangle, bool)
	foregroundGame() uintptr
	atHome(uintptr) bool
	cursor() (int, int, bool)
	moveCursor(int, int) bool
	mouseDown() bool
	capture(image.Rectangle, bool) (*image.RGBA, error)
}

type gameScreen struct{}

func (gameScreen) client() (image.Rectangle, bool) { return overlay.GameClient() }
func (gameScreen) foregroundGame() uintptr {
	hwnd := overlay.ForegroundWindow()
	if overlay.IsGameWindow(hwnd) {
		return hwnd
	}
	return 0
}
func (gameScreen) atHome(hwnd uintptr) bool { return stashAtHome(hwnd) }
func (gameScreen) cursor() (int, int, bool) { return overlay.CursorPosition() }
func (gameScreen) moveCursor(x, y int) bool { return overlay.MoveCursor(x, y) }
func (gameScreen) mouseDown() bool          { return overlay.MouseButtonDown() }
func (gameScreen) capture(r image.Rectangle, layered bool) (*image.RGBA, error) {
	return overlay.CaptureScreenRect(r, layered)
}

type screenReads struct {
	layers                      sync.RWMutex // a report waits for overlapping OCR exclusions to finish
	source                      captureSource
	inventory, ritual, feedback screenReader
}

func (s *screenReads) captureSource() captureSource {
	if s.source != nil {
		return s.source
	}
	return gameScreen{}
}

type screenReader struct {
	busy atomic.Bool
	mu   sync.Mutex
	next time.Time
}

func (r *screenReader) due(now time.Time, interval time.Duration, force bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !force && now.Before(r.next) {
		return false
	}
	r.next = now.Add(interval)
	return true
}

func (r *screenReader) resetInterval() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.next = time.Time{}
}

type readOptions struct {
	foreground bool
	atHome     func() bool
	interval   time.Duration
}

var errReadSkipped = errors.New("screen read skipped")
var errNoGame = errors.New(PlaceNoGame)

type screenRead struct {
	layers  *sync.RWMutex
	client  image.Rectangle
	source  captureSource
	exclude func(image.Rectangle) func()
	reader  *screenReader
}

// beginRead holds the feature until processing completes, including follow-up
// regions such as stash slots or the gold below the inventory.
func (s *AppService) beginRead(r *screenReader, o readOptions) (*screenRead, error) {
	if !r.busy.CompareAndSwap(false, true) {
		return nil, errReadSkipped
	}
	held := false
	defer func() {
		if !held {
			r.busy.Store(false)
		}
	}()
	src := s.screen.captureSource()
	if o.foreground && src.foregroundGame() == 0 || o.atHome != nil && !o.atHome() ||
		o.interval > 0 && !r.due(time.Now(), o.interval, false) {
		return nil, errReadSkipped
	}
	client, ok := src.client()
	if !ok || client.Empty() {
		return nil, errNoGame
	}
	held = true
	return &screenRead{client: client, source: src, exclude: s.boxesOutOfRead, reader: r, layers: &s.screen.layers}, nil
}
func (f *screenRead) close() { f.reader.busy.Store(false) }

// withRegion keeps Boxes excluded across setup and repeated samples of a region.
func (f *screenRead) withRegion(area image.Rectangle, read func(grab func() (*image.RGBA, error)) error) error {
	if area.Empty() || !area.In(f.client) {
		return errors.New("screen read outside client")
	}
	f.layers.RLock()
	defer f.layers.RUnlock()
	defer f.exclude(area)()
	return read(func() (*image.RGBA, error) { return f.source.capture(area, false) })
}

func (f *screenRead) picture(area image.Rectangle, prepare func() func()) (*image.RGBA, error) {
	var img *image.RGBA
	err := f.withRegion(area, func(grab func() (*image.RGBA, error)) error {
		if prepare != nil {
			defer prepare()()
		}
		var err error
		img, err = grab()
		return err
	})
	return img, err
}

func pollScreen(ctx context.Context, tick func() time.Duration) {
	for {
		wait := tick()
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Inventory UI dimensions are fractions of client height, including on ultrawide.
type inventoryGeometry struct {
	guess             invscan.Grid
	right, top, scale float64
	title             image.Point
}

func inventoryGeometryFor(client image.Rectangle) inventoryGeometry {
	h := float64(client.Dy())
	g := invscan.InventoryGuess(client.Dx(), client.Dy())
	return inventoryGeometry{g, g.X - 0.05*h, 0.1 * h, h / 2160, image.Pt(client.Max.X-int(0.32*h), client.Min.Y+int(0.065*h))}
}

// inventoryReadArea is the part of the screen a read of the inventory takes
// (the grid where it should be in client, with a margin for invscan.Align),
// and the grid's guess within it.
func inventoryReadArea(client image.Rectangle) (image.Rectangle, invscan.Grid) {
	guess := invscan.InventoryGuess(client.Dx(), client.Dy())
	margin := guess.Cell * 0.3
	area := image.Rect(
		client.Min.X+int(guess.X-margin), client.Min.Y+int(guess.Y-margin),
		client.Min.X+int(guess.X+float64(guess.Cols)*guess.Cell+margin), client.Min.Y+int(guess.Y+float64(guess.Rows)*guess.Cell+margin))
	local := guess
	local.X, local.Y = margin, margin
	return area, local
}
