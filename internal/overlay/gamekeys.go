package overlay

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// What the app does to the game with keys and the clipboard: copying the
// hovered item and typing a chat line. Both wait, for keys to come up, for the
// game to draw, for another program to close the clipboard, and the player may
// switch windows or copy something in any of these waits. So neither trusts a
// check made before a wait: everything it depends on is asked again right
// before the keys go out, with nothing but the keys after it, and the
// clipboard is given back only while it still holds what was put there.

const (
	vkMenu       = 0x12
	vkControl    = 0x11
	vkC          = 0x43
	vkShift      = 0x10
	vkReturn     = 0x0D
	vkA          = 0x41
	vkV          = 0x56
	vkLeftShift  = 0xA0
	vkRightShift = 0xA1
	vkLeftAlt    = 0xA4
	vkRightAlt   = 0xA5
)

type keyStep struct {
	vk uintptr
	up bool
}

// gameIO is what this file needs of Windows; tests put a scripted one in.
type gameIO interface {
	foreground() uintptr
	activate(hwnd uintptr)
	keyDown(vk uintptr) bool
	key(vk uintptr, up bool)
	// send hands over all steps at once: no other input lands in between.
	send(steps []keyStep) bool
	// sequence changes whenever the clipboard does, and not when it is read.
	// Asking does not open the clipboard, so it never stands in the way of the
	// game's own copy.
	sequence() uint32
	// readText is the clipboard's text ("" when it holds none) and its number.
	// It reports false while another program keeps the clipboard.
	readText() (text string, seq uint32, ok bool)
	// putText puts text on the clipboard, only if its number still is seq; no
	// other program can get in between the two. It reads nothing.
	putText(text string, seq uint32) bool
	now() time.Time
	sleep(time.Duration)
}

// altSettle is how long the game is given between an Alt pressed here and
// the copy keys: it draws the item's advanced text first. altGone is the same
// for an Alt that has come up, and altRelease how long the player is given to
// let the shortcut go before its Alt is lifted here.
const (
	altSettle  = 90 * time.Millisecond
	altGone    = 60 * time.Millisecond
	altRelease = 250 * time.Millisecond
	// altJoin is the wait before a copy under the player's own Alt, pressed a
	// moment before the shortcut's key.
	altJoin = 25 * time.Millisecond
)

// CopyHoveredItem is the text of the item under the cursor, "" when the game
// copies none. game is the window the keys are meant for, refocused that it
// only just got the focus and never saw the shortcut's Alt.
//
// One key press reads one item (GGG's third-party policy): the advanced text,
// with tiers and roll ranges, is asked for first, and the plain one only when
// nothing came, as for currency, which the game does not copy with Alt down.
func CopyHoveredItem(game uintptr, refocused bool) string {
	return copyItem(osIO, game, refocused)
}

// CopyHoveredItemAside asks for the advanced text alone and gives the clipboard
// back what it held, unless something else was copied meanwhile. A single
// request, waited out: the answer to a second one could come after that.
func CopyHoveredItemAside(game uintptr) string {
	return copyItemAside(osIO, game)
}

func copyItem(io gameIO, game uintptr, refocused bool) string {
	c := newItemCopy(io, game, io.sequence())
	if !c.advanced(refocused, 25*time.Millisecond, 200*time.Millisecond) {
		c.plain()
	}
	return c.text
}

func copyItemAside(io gameIO, game uintptr) string {
	held, seq, ok := io.readText()
	if !ok {
		return "" // what it holds would be lost
	}
	c := newItemCopy(io, game, seq)
	const patience = 600 * time.Millisecond
	if !c.advanced(false, patience, patience) {
		return "" // what came, if anything, is somebody else's
	}
	if held != "" {
		io.putText(held, c.seen)
	}
	return c.text
}

// itemCopy is one key press's copy.
type itemCopy struct {
	gameIO
	game   uintptr
	before uint32 // the clipboard's number when the key was pressed
	seen   uint32 // its number when it was last read here
	sent   bool   // copy keys went out: what comes may be the item
	lifted bool   // an Alt came up for this copy; the game has to see that
	text   string
}

func newItemCopy(io gameIO, game uintptr, seq uint32) *itemCopy {
	return &itemCopy{gameIO: io, game: game, before: seq, seen: seq}
}

// untouched tells whether the game is in front and nothing was copied since
// the key was pressed. ready also wants the keys held that the copy is for:
// with Shift down they are another shortcut, and Alt tells the two texts apart.
func (c *itemCopy) untouched() bool {
	return c.foreground() == c.game && c.sequence() == c.before
}

func (c *itemCopy) ready(alt bool) bool {
	return c.untouched() && c.keyDown(vkMenu) == alt && !c.keyDown(vkShift)
}

// advanced copies with Alt down and reports whether an item came. The Alt is
// the player's own while the shortcut is held, so the game sees no second one
// and its tooltip does not flicker; otherwise the left one is pressed here,
// and lifted again whatever the player's does meanwhile: one that stayed down
// would be stuck once the player let go. held and pressed are how long the game
// is given to answer in either case.
func (c *itemCopy) advanced(refocused bool, held, pressed time.Duration) bool {
	if !refocused && c.keyDown(vkMenu) && !c.keyDown(vkShift) {
		c.sleep(altJoin)
		if c.ready(true) {
			c.lifted = true // by the time a plain copy follows
			c.press()
			return c.await(held)
		}
	}
	if !c.letGo(vkLeftShift, vkRightShift) || !c.untouched() {
		return false
	}
	c.lifted = true
	defer c.key(vkLeftAlt, true)
	for range 2 { // the player's own Alt coming up meanwhile takes this one along
		c.key(vkLeftAlt, false)
		c.sleep(altSettle)
		if c.ready(true) {
			c.press()
			return c.await(pressed)
		}
		if !c.untouched() {
			break
		}
	}
	return false
}

// plain copies without Alt, or waits on for the advanced text when that has
// been asked for and the plain one no longer can be.
func (c *itemCopy) plain() {
	c.lifted = c.lifted || c.keyDown(vkMenu)
	if c.letGo(vkLeftAlt, vkRightAlt, vkLeftShift, vkRightShift) {
		if c.lifted {
			c.sleep(altGone)
		}
		if c.ready(false) {
			c.press()
		}
	}
	// What came without any copy of ours is not the item.
	if c.sent {
		c.await(300 * time.Millisecond)
	}
}

// letGo waits a moment for the player to let the keys go, then lifts those
// still down; left and right are told apart, as lifting one leaves the other.
// It lifts none once the game is no longer in front, and reports that.
func (c *itemCopy) letGo(keys ...uintptr) bool {
	deadline := c.now().Add(altRelease)
	for slices.ContainsFunc(keys, c.keyDown) && c.now().Before(deadline) {
		c.sleep(4 * time.Millisecond)
	}
	for _, vk := range keys {
		if c.foreground() != c.game {
			return false
		}
		if c.keyDown(vk) {
			c.key(vk, true)
		}
	}
	return true
}

func (c *itemCopy) press() {
	c.sent = true
	defer c.key(vkControl, true)
	c.key(vkControl, false)
	defer c.key(vkC, true)
	c.key(vkC, false)
	c.sleep(20 * time.Millisecond)
}

// await reads what is copied within wait and reports whether an item came.
// Each content is read once, and nothing after an item.
func (c *itemCopy) await(wait time.Duration) bool {
	for deadline := c.now().Add(wait); c.now().Before(deadline); c.sleep(4 * time.Millisecond) {
		if c.sequence() == c.seen {
			continue
		}
		text, seq, ok := c.readText()
		if !ok {
			continue
		}
		c.seen = seq
		if text != "" {
			c.text = text
		}
		if copiedItem(text) {
			return true
		}
	}
	return false
}

// copiedItem tells an item's text from anything else on the clipboard: a header
// the game writes, with a section after it. Some gems copy without the "Item
// Class:" line; a game client in another language writes its own words.
func copiedItem(text string) bool {
	if !strings.Contains(text, "\n--------") {
		return false
	}
	return strings.Contains(text, "Rarity:") && (strings.Contains(text, "Item Class:") || strings.Contains(text, "Rarity: Gem")) ||
		DetectLocale(text) != nil
}

// What can keep a chat line from being typed.
var (
	ErrGameLeft      = errors.New("the game lost the focus")
	ErrKeysHeld      = errors.New("modifier keys stayed down")
	ErrClipboardBusy = errors.New("clipboard unavailable")
	errKeysRefused   = errors.New("Windows took no keys")
)

// chatRelease is how long the player has to let the shortcut's modifiers go;
// with one down, Enter would arrive as Ctrl+Enter. chatPaste is how long the
// game has to take the line off the clipboard.
const (
	chatRelease = time.Second
	chatPaste   = 400 * time.Millisecond
	// clipboardPatience is how long another program may look at the line before
	// it is given up, and with it what the clipboard held.
	clipboardPatience = 3 * time.Second
)

// TypeChatLine types a line into the chat of game, as the trade tools do:
// Enter opens the chat, Ctrl+A and Ctrl+V replace whatever was typed there,
// Enter sends it. It all goes in one batch, so the chat box is gone before the
// game draws it. The line travels on the clipboard, which gets back what it
// held.
func TypeChatLine(game uintptr, line string) error { return typeChatLine(osIO, game, line) }

func typeChatLine(io gameIO, game uintptr, line string) error {
	modifiers := func() bool { return io.keyDown(vkMenu) || io.keyDown(vkControl) || io.keyDown(vkShift) }
	for deadline := io.now().Add(chatRelease); modifiers(); io.sleep(10 * time.Millisecond) {
		if !io.now().Before(deadline) {
			return ErrKeysHeld
		}
	}
	if io.foreground() != game {
		return ErrGameLeft // before the clipboard is touched at all
	}
	before, seq, ok := io.readText()
	if !ok || !io.putText(line, seq) {
		return ErrClipboardBusy
	}
	// The number is the line's only when the line is what it stands for:
	// somebody may have written since.
	now, ours, ok := io.readText()
	for deadline := io.now().Add(clipboardPatience); !ok && io.now().Before(deadline); now, ours, ok = io.readText() {
		io.sleep(10 * time.Millisecond)
	}
	if !ok || now != line {
		return ErrClipboardBusy
	}
	if before != "" {
		defer func() { io.putText(before, ours) }()
	}
	switch {
	case modifiers():
		return ErrKeysHeld
	case io.sequence() != ours:
		return ErrClipboardBusy // another program's text would be sent
	case io.foreground() != game:
		return ErrGameLeft
	}
	if !io.send([]keyStep{
		{vkReturn, false}, {vkReturn, true},
		{vkControl, false}, {vkA, false}, {vkA, true}, {vkV, false}, {vkV, true}, {vkControl, true},
		{vkReturn, false}, {vkReturn, true},
	}) {
		return errKeysRefused
	}
	io.sleep(chatPaste)
	return nil
}

// A GameTarget is the game a key press or a click is for, and where the player
// was then. Both are settled at that moment: by the time it is its turn another
// client may be in front, or a window the player has gone on to.
type GameTarget struct{ Game, From uintptr }

// AimAtGame is the target of what the player asks for now.
func AimAtGame() GameTarget { return GameTarget{gameWindow(), ForegroundWindow()} }

// Focus gives keyboard focus back to the game so the synthesized copy
// shortcut reaches it and not our own window. ok reports that it is in front
// afterwards, switched that focus had to be moved. A window the player has gone
// on to since keeps the focus.
func (t GameTarget) Focus() (switched, ok bool) {
	if t.Game == 0 {
		return false, false
	}
	return focusWindow(osIO, t.Game, t.From)
}

func focusWindow(io gameIO, g, from uintptr) (switched, ok bool) {
	if io.foreground() == g {
		return false, true
	}
	for attempt := range 2 {
		if now := io.foreground(); now != from && now != 0 && from != 0 {
			return attempt > 0, false // the player went on to another window
		}
		if attempt == 1 {
			// Windows refuses SetForegroundWindow unless the caller received
			// the last input event; a synthetic Alt tap satisfies that rule.
			io.key(vkMenu, false)
			io.key(vkMenu, true)
		}
		io.activate(g)
		for deadline := io.now().Add(250 * time.Millisecond); io.now().Before(deadline); io.sleep(10 * time.Millisecond) {
			if io.foreground() == g {
				// Let the client process the activation before keys arrive.
				io.sleep(80 * time.Millisecond)
				return true, io.foreground() == g
			}
		}
	}
	return true, false
}
