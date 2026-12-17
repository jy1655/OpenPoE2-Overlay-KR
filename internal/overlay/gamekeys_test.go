package overlay

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	gameWin    = uintptr(1)
	browserWin = uintptr(2)
)

const (
	advancedText = "Item Class: Rings\nRarity: Rare\nDoom Loop\nGold Ring\n--------\n{ Prefix Modifier }\n+50 to maximum Life"
	plainText    = "Item Class: Stackable Currency\nRarity: Currency\nExalted Orb\n--------\nStack Size: 3/20"
)

// scriptedIO plays the game, the player and the clipboard. Time passes only in
// sleep, which is where everything happens that the code under test waits out.
type scriptedIO struct {
	t     *testing.T
	clock time.Duration
	front uintptr
	down  map[uintptr]bool

	clip  string
	seq   uint32
	busy  bool // another program keeps the clipboard open
	reads int
	items int // reads of an item's text

	// What the game copies, by whether Alt is down ("" for nothing), and how
	// long it takes.
	advanced, plain string
	takes           time.Duration

	at     []event // what the player and others do, by time
	log    []string
	chat   []string // lines sent in the game
	astray []string // keys that went to another window
}

type event struct {
	when time.Duration
	do   func(*scriptedIO)
}

func newIO(t *testing.T) *scriptedIO {
	return &scriptedIO{t: t, front: gameWin, down: map[uintptr]bool{}, clip: "mine", seq: 7, takes: 4 * time.Millisecond}
}

func (s *scriptedIO) on(when time.Duration, do func(*scriptedIO)) {
	s.at = append(s.at, event{when, do})
}
func (s *scriptedIO) write(text string) { s.clip = text; s.seq += 3 }

func (s *scriptedIO) foreground() uintptr   { return s.front }
func (s *scriptedIO) activate(hwnd uintptr) { s.log = append(s.log, fmt.Sprint("activate ", hwnd)) }
func (s *scriptedIO) now() time.Time        { return time.Unix(0, 0).Add(s.clock) }
func (s *scriptedIO) sequence() uint32      { return s.seq }

func (s *scriptedIO) keyDown(vk uintptr) bool {
	switch vk {
	case vkMenu:
		return s.down[vkLeftAlt] || s.down[vkRightAlt]
	case vkShift:
		return s.down[vkLeftShift] || s.down[vkRightShift]
	}
	return s.down[vk]
}

func (s *scriptedIO) key(vk uintptr, up bool) {
	if vk == vkMenu {
		vk = vkLeftAlt
	}
	s.down[vk] = !up
	if s.front != gameWin {
		s.astray = append(s.astray, fmt.Sprintf("%#x %t", vk, up))
	}
	if vk != vkC || up || !s.down[vkControl] || s.front != gameWin {
		return
	}
	if s.keyDown(vkShift) {
		s.log = append(s.log, "another shortcut")
		return
	}
	s.log = append(s.log, fmt.Sprint("copy alt=", s.keyDown(vkMenu)))
	text := s.plain
	if s.keyDown(vkMenu) {
		text = s.advanced
	}
	if text != "" {
		s.on(s.clock+s.takes, func(s *scriptedIO) { s.write(text) })
	}
}

func (s *scriptedIO) send(steps []keyStep) bool {
	if s.front != gameWin {
		s.astray = append(s.astray, "a chat line")
		return true
	}
	if s.keyDown(vkMenu) || s.keyDown(vkControl) || s.keyDown(vkShift) {
		s.log = append(s.log, "sent under a modifier")
	}
	s.chat = append(s.chat, s.clip)
	return true
}

func (s *scriptedIO) readText() (string, uint32, bool) {
	if s.busy {
		return "", 0, false
	}
	s.reads++
	if copiedItem(s.clip) {
		s.items++
	}
	return s.clip, s.seq, true
}

func (s *scriptedIO) putText(text string, seq uint32) bool {
	if s.busy || s.seq != seq {
		return false
	}
	s.write(text)
	return true
}

func (s *scriptedIO) sleep(d time.Duration) {
	end := s.clock + d
	for {
		next := -1
		for i, e := range s.at {
			if e.when <= end && (next < 0 || e.when < s.at[next].when) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		e := s.at[next]
		s.at = slices.Delete(s.at, next, next+1)
		s.clock = max(s.clock, e.when)
		e.do(s)
	}
	s.clock = end
}

// settled fails when a key was left down, or one went to another window.
func (s *scriptedIO) settled(player ...uintptr) {
	s.t.Helper()
	for vk, down := range s.down {
		if down && !slices.Contains(player, vk) {
			s.t.Errorf("key %#x was left down", vk)
		}
	}
	if len(s.astray) > 0 {
		s.t.Errorf("another window got %v", s.astray)
	}
}

func leave(s *scriptedIO) { s.front = browserWin }

func TestCopyReadsOneItemPerKeyPress(t *testing.T) {
	for _, tc := range []struct {
		name            string
		alt, refocused  bool
		advanced, plain string
		takes           time.Duration
		want            string
		copies          int
	}{
		{"under the player's Alt", true, false, advancedText, plainText, 4, advancedText, 1},
		{"Alt let go already", false, false, advancedText, plainText, 4, advancedText, 1},
		{"just back in the game", true, true, advancedText, plainText, 4, advancedText, 1},
		{"currency", true, false, "", plainText, 4, plainText, 2},
		{"a late answer", true, false, advancedText, plainText, 60, advancedText, 1},
		{"nothing there", false, false, "", "", 4, "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			io := newIO(t)
			io.advanced, io.plain, io.takes = tc.advanced, tc.plain, tc.takes*time.Millisecond
			io.down[vkLeftAlt] = tc.alt
			io.on(80*time.Millisecond, func(s *scriptedIO) {
				if tc.alt && !tc.refocused {
					s.down[vkLeftAlt] = false
				}
			})
			if got := copyItem(io, gameWin, tc.refocused); got != tc.want {
				t.Errorf("copied %q", got)
			}
			if copies := len(io.log); copies != tc.copies {
				t.Errorf("%d copies: %v", copies, io.log)
			}
			if io.reads > 1 {
				t.Errorf("the clipboard was read %d times", io.reads)
			}
			if tc.alt && !tc.refocused {
				io.settled(vkLeftAlt)
			} else {
				io.settled()
			}
		})
	}
}

// Wherever in a copy the player leaves the game, no key reaches the other
// window, its modifiers are not lifted there, and none of ours stays down.
func TestCopyStopsWhenTheGameIsLeft(t *testing.T) {
	for _, alt := range []bool{true, false} {
		for ms := time.Duration(0); ms <= 700; ms += 5 {
			io := newIO(t)
			io.plain = plainText // currency: both copies are tried
			io.down[vkLeftAlt] = alt
			io.on(ms*time.Millisecond, leave)
			copyItem(io, gameWin, false)
			// The release of a key pressed in the game is no astray key.
			var astray []string
			for _, key := range io.astray {
				if !strings.HasSuffix(key, " true") {
					astray = append(astray, key)
				}
			}
			io.astray = astray
			io.settled(vkLeftAlt)
			if alt && !io.down[vkLeftAlt] && ms < 250 {
				t.Errorf("left after %d ms: the player's Alt was lifted in the other window", ms)
			}
			if t.Failed() {
				t.Fatalf("left after %d ms, Alt held: %t", ms, alt)
			}
		}
	}
}

func TestCopyWaitsForShiftAndNeverSendsItAlong(t *testing.T) {
	io := newIO(t)
	io.advanced = advancedText
	io.down[vkLeftAlt], io.down[vkRightShift] = true, true // the quick filter's Alt+Shift+H
	if got := copyItem(io, gameWin, false); got != advancedText {
		t.Errorf("copied %q", got)
	}
	io.settled()

	// Pressed while the game draws the advanced text: another shortcut by now.
	io = newIO(t)
	io.advanced, io.plain = advancedText, plainText
	io.on(50*time.Millisecond, func(s *scriptedIO) { s.down[vkLeftShift] = true })
	copyItem(io, gameWin, false)
	if slices.Contains(io.log, "another shortcut") {
		t.Error("copied with Shift down")
	}
	io.settled()
}

// Another program's text in the middle of a copy is not read again as the
// answer to the second one, and what comes when nothing was asked for is not
// the item.
func TestCopyTakesEachContentOnce(t *testing.T) {
	io := newIO(t)
	io.down[vkLeftAlt] = true
	io.on(30*time.Millisecond, func(s *scriptedIO) { s.write("a password") })
	copyItem(io, gameWin, false)
	if io.reads != 1 {
		t.Errorf("read %d times", io.reads)
	}

	io = newIO(t)
	io.on(5*time.Millisecond, func(s *scriptedIO) { s.write(advancedText) }) // another tool's copy
	if got := copyItem(io, gameWin, false); got != "" || len(io.log) != 0 {
		t.Errorf("took %q after %v", got, io.log)
	}

	// Held by another program for a while: nothing read, nothing lost.
	io = newIO(t)
	io.advanced, io.busy = advancedText, true
	io.on(150*time.Millisecond, func(s *scriptedIO) { s.busy = false })
	if got := copyItem(io, gameWin, false); got != advancedText || io.reads != 1 {
		t.Errorf("read %q in %d reads", got, io.reads)
	}
}

func TestCraftCopyGivesTheClipboardBack(t *testing.T) {
	io := newIO(t)
	io.advanced = advancedText
	if got := copyItemAside(io, gameWin); got != advancedText || io.clip != "mine" || io.items != 1 {
		t.Errorf("copied %q in %d reads, the clipboard holds %q", got, io.items, io.clip)
	}

	// Slow answers: a second request would be answered after the clipboard
	// has been given back.
	io = newIO(t)
	io.advanced, io.plain, io.takes = advancedText, plainText, 60*time.Millisecond
	io.down[vkLeftAlt] = true
	io.on(50*time.Millisecond, func(s *scriptedIO) { s.down[vkLeftAlt] = false })
	got := copyItemAside(io, gameWin)
	io.sleep(2 * time.Second)
	if got != advancedText || io.clip != "mine" || len(io.log) != 1 {
		t.Errorf("copied %q with %v, the clipboard holds %q", got, io.log, io.clip)
	}

	// Something else is copied where no item is.
	io = newIO(t)
	io.on(150*time.Millisecond, func(s *scriptedIO) { s.write("newer") })
	if got := copyItemAside(io, gameWin); got != "" || io.clip != "newer" {
		t.Errorf("copied %q, the clipboard holds %q", got, io.clip)
	}

	// Text that only starts like an item is somebody else's too.
	io = newIO(t)
	io.on(150*time.Millisecond, func(s *scriptedIO) { s.write("아이템 희귀도: 젬") })
	if got := copyItemAside(io, gameWin); got != "" || io.clip != "아이템 희귀도: 젬" {
		t.Errorf("copied %q, the clipboard holds %q", got, io.clip)
	}

	// The shortcut's keys come up one after the other, the Alt while the one
	// pressed here waits for the game.
	io = newIO(t)
	io.advanced = advancedText
	io.down[vkLeftAlt], io.down[vkLeftShift] = true, true
	io.on(100*time.Millisecond, func(s *scriptedIO) { s.down[vkLeftShift] = false })
	io.on(150*time.Millisecond, func(s *scriptedIO) { s.down[vkLeftAlt] = false })
	if got := copyItemAside(io, gameWin); got != advancedText || len(io.log) != 1 {
		t.Errorf("copied %q with %v", got, io.log)
	}
	io.settled()

	// What it holds cannot be read, so it cannot be given back either.
	io = newIO(t)
	io.advanced, io.busy = advancedText, true
	io.on(5*time.Millisecond, func(s *scriptedIO) { s.busy = false })
	if got := copyItemAside(io, gameWin); got != "" || io.clip != "mine" {
		t.Errorf("copied %q, the clipboard holds %q", got, io.clip)
	}

	// The player copies something as the item comes in.
	io = newIO(t)
	io.advanced = advancedText
	read := &readHook{scriptedIO: io, after: 2, do: func() { io.write("newer") }}
	copyItemAside(read, gameWin)
	if io.clip != "newer" {
		t.Errorf("the clipboard holds %q", io.clip)
	}

	// No item: nothing was put there, so nothing is written either.
	io = newIO(t)
	before := io.seq
	if got := copyItemAside(io, gameWin); got != "" || io.seq != before {
		t.Errorf("copied %q, clipboard written: %t", got, io.seq != before)
	}
}

// readHook does something right after a given read of the clipboard.
type readHook struct {
	*scriptedIO
	after int
	do    func()
}

func (h *readHook) readText() (string, uint32, bool) {
	text, seq, ok := h.scriptedIO.readText()
	if h.reads == h.after {
		h.do()
	}
	return text, seq, ok
}

func TestKeysComeUpWhenACopyPanics(t *testing.T) {
	io := newIO(t)
	io.advanced = advancedText
	func() {
		defer func() { _ = recover() }()
		copyItem(&readHook{scriptedIO: io, after: 1, do: func() { panic("clipboard") }}, gameWin, false)
	}()
	io.settled()
}

func TestChatLineGoesToTheGameOnly(t *testing.T) {
	io := newIO(t)
	if err := typeChatLine(io, gameWin, "/hideout"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(io.chat, []string{"/hideout"}) || io.clip != "mine" {
		t.Errorf("sent %q, the clipboard holds %q", io.chat, io.clip)
	}
	io.settled()

	// Alt+Tab with the shortcut's modifier still down.
	io = newIO(t)
	io.down[vkLeftAlt] = true
	io.on(100*time.Millisecond, leave)
	io.on(150*time.Millisecond, func(s *scriptedIO) { s.down[vkLeftAlt] = false })
	if err := typeChatLine(io, gameWin, "/hideout"); err != ErrGameLeft || len(io.chat) > 0 || io.clip != "mine" {
		t.Errorf("%v, sent %q, the clipboard holds %q", err, io.chat, io.clip)
	}
	io.settled()

	// A modifier that stays down makes Enter another key.
	io = newIO(t)
	io.down[vkControl] = true
	if err := typeChatLine(io, gameWin, "/hideout"); err != ErrKeysHeld || len(io.chat) > 0 {
		t.Errorf("%v, sent %q", err, io.chat)
	}
}

// writeHook does something while the line is put on the clipboard, which can
// take as long as another program keeps it open.
type writeHook struct {
	*scriptedIO
	do func()
}

func (h *writeHook) putText(text string, seq uint32) bool {
	ok := h.scriptedIO.putText(text, seq)
	if h.do != nil {
		do := h.do
		h.do = nil
		do()
	}
	return ok
}

func TestChatLineIsCheckedAfterTheClipboard(t *testing.T) {
	io := newIO(t)
	if err := typeChatLine(&writeHook{io, func() { leave(io) }}, gameWin, "/hideout"); err != ErrGameLeft || io.clip != "mine" {
		t.Errorf("%v, the clipboard holds %q", err, io.clip)
	}
	io.settled()

	io = newIO(t)
	if err := typeChatLine(&writeHook{io, func() { io.write("a password") }}, gameWin, "/hideout"); err == nil || len(io.chat) > 0 || io.clip != "a password" {
		t.Errorf("%v, sent %q, the clipboard holds %q", err, io.chat, io.clip)
	}
}

// A clipboard manager looks at the line for longer than one read waits.
func TestChatLineWaitsForAClipboardManager(t *testing.T) {
	io := newIO(t)
	hook := &writeHook{io, func() {
		io.busy = true
		io.on(io.clock+500*time.Millisecond, func(s *scriptedIO) { s.busy = false })
	}}
	if err := typeChatLine(hook, gameWin, "/hideout"); err != nil || len(io.chat) != 1 || io.clip != "mine" {
		t.Errorf("%v, sent %q, the clipboard holds %q", err, io.chat, io.clip)
	}
}

// What the player copies while the line is out is kept, the same words too.
func TestChatLineKeepsANewerClipboard(t *testing.T) {
	for _, text := range []string{"newer", "/hideout"} {
		io := newIO(t)
		io.on(200*time.Millisecond, func(s *scriptedIO) { s.write(text) })
		if err := typeChatLine(io, gameWin, "/hideout"); err != nil || io.clip != text {
			t.Errorf("%v, the clipboard holds %q, want %q", err, io.clip, text)
		}
	}
}

func TestFocusIsNotTakenFromAnotherWindow(t *testing.T) {
	const ours = uintptr(3)
	io := newIO(t)
	io.front = ours
	io.on(30*time.Millisecond, func(s *scriptedIO) { s.front = gameWin })
	if switched, ok := focusWindow(io, gameWin, ours); !switched || !ok {
		t.Errorf("switched %t, in front %t", switched, ok)
	}

	// The game never comes and the player goes on to the browser.
	io = newIO(t)
	io.front = ours
	io.on(100*time.Millisecond, leave)
	if _, ok := focusWindow(io, gameWin, ours); ok || len(io.log) != 1 {
		t.Errorf("in front %t after %v", ok, io.log)
	}
	io.settled()

	// Left again while the game takes the focus in.
	io = newIO(t)
	io.front = ours
	io.on(30*time.Millisecond, func(s *scriptedIO) { s.front = gameWin })
	io.on(60*time.Millisecond, leave)
	if _, ok := focusWindow(io, gameWin, ours); ok {
		t.Error("the game counts as in front after the player left it")
	}

	// Left between the click on a whisper's button and its turn.
	io = newIO(t)
	io.front = browserWin
	if _, ok := focusWindow(io, gameWin, ours); ok || len(io.log) != 0 {
		t.Errorf("in front %t after %v", ok, io.log)
	}
}
