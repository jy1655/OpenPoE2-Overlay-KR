//go:build windows

package overlay

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The clipboard belongs to the window station, so the test runs in a process
// on a station of its own and never touches the player's.
func TestClipboardIsGivenBackOnlyWhileItIsOurs(t *testing.T) {
	if os.Getenv("OPENPOE2_CLIPBOARD_TEST") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), "OPENPOE2_CLIPBOARD_TEST=1")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS") {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	station, _, err := user32.NewProc("CreateWindowStationW").Call(0, 0, 0x37F, 0)
	if station == 0 {
		t.Fatal(err)
	}
	if ok, _, err := user32.NewProc("SetProcessWindowStation").Call(station); ok == 0 {
		t.Fatal(err)
	}
	// The threads need a desktop of that station; the first one made there is it.
	name, _ := syscall.UTF16PtrFromString("test")
	if desktop, _, err := user32.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(name)), 0, 0, 0, 0x1FF, 0); desktop == 0 {
		t.Fatal(err)
	}

	io := windowsIO{}
	const mine, line, other = "내가 복사한 글", "/hideout", "새로 복사한 글"
	_, first, ok := io.replaceText(mine, io.sequence())
	if !ok {
		t.Fatal("not written")
	}
	before, ours, ok := io.replaceText(line, first)
	if !ok || before != mine || ours == first {
		t.Fatalf("held %q, number %d after %d, %t", before, ours, first, ok)
	}
	// Reading is no change.
	if text, seq, ok := io.readText(); !ok || text != line || seq != ours {
		t.Fatalf("read %q, number %d, want %d", text, seq, ours)
	}
	// Given back while it is ours, and only once.
	if _, _, ok := io.replaceText(mine, ours); !ok {
		t.Fatal("not given back")
	}
	if _, _, ok := io.replaceText("again", ours); ok {
		t.Fatal("given back twice")
	}
	// The same text copied anew is a newer clipboard all the same.
	_, ours, _ = io.replaceText(line, io.sequence())
	io.replaceText(line, ours)
	if _, _, ok := io.replaceText(mine, ours); ok {
		t.Fatal("a newer copy of the same text was overwritten")
	}
	io.replaceText(other, io.sequence())
	if text, _, _ := io.readText(); text != other {
		t.Fatalf("read %q", text)
	}
	// While another program has it open, neither call waits for ever.
	done, ok := openClipboard(time.Second)
	if !ok {
		t.Fatal("not opened")
	}
	read := make(chan bool)
	go func() { _, _, ok := io.readText(); read <- ok }()
	if <-read {
		t.Error("read a clipboard another thread had open")
	}
	done()
}
