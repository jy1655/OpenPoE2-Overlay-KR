package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// GGG's third-party policy allows reading the screen or the clipboard only
// once per manual key press. These tests keep the screen reads where a
// shortcut or a button starts them:
//
//   - only the functions in screenReadSites read the screen; a new one has
//     to be added here, after checking that only a key press reaches it;
//   - no background loop of the app (a function whose name ends in "Loop",
//     or pollScreen) reaches a screen read through the package's calls.
//
// The call graph goes by name, ignoring receivers, so it errs on the side
// of finding a path.

// screenReadPrimitives are the calls that read the game's screen.
var screenReadPrimitives = []string{"beginRead", "ReadGameText", "ReadGamePanels", "CaptureScreenRect"}

// screenReadSites are the functions that call a screen read directly, each
// reached from a shortcut (bootstrap.go hotkeyActions) or a button.
var screenReadSites = []string{
	"beginRead",        // the read itself
	"capture",          // gameScreen.capture, the read beginRead hands out
	"captureInventory", // inventory scan shortcut
	"scanStash",        // stash shortcut
	"readRitual",       // ritual shortcut
	"readExpedition",   // expedition shortcut
	"itemFromScreen",   // price check shortcut, when the clipboard has no item
	"initFeatures",     // feedback's game screenshot, a button in the feedback form
}

func appFuncs(t *testing.T) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string][]string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var used []string
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					used = append(used, x.Sel.Name)
				case *ast.Ident:
					used = append(used, x.Name)
				}
				return true
			})
			calls[fn.Name.Name] = append(calls[fn.Name.Name], used...)
		}
	}
	return calls
}

func TestScreenReadsOnlyFromShortcuts(t *testing.T) {
	calls := appFuncs(t)
	var direct []string
	for name, used := range calls {
		for _, p := range screenReadPrimitives {
			if name != p && slices.Contains(used, p) {
				direct = append(direct, name)
				break
			}
		}
	}
	sort.Strings(direct)
	for _, name := range direct {
		if !slices.Contains(screenReadSites, name) {
			t.Errorf("%s reads the screen but is not a known shortcut read: check that only a key press reaches it, then list it in screenReadSites", name)
		}
	}

	// Which functions reach a screen read, through the package's calls.
	reads := map[string]bool{}
	for _, p := range screenReadPrimitives {
		reads[p] = true
	}
	for changed := true; changed; {
		changed = false
		for name, used := range calls {
			if reads[name] {
				continue
			}
			for _, u := range used {
				if reads[u] && u != name {
					reads[name], changed = true, true
					break
				}
			}
		}
	}
	for name := range calls {
		if (strings.HasSuffix(name, "Loop") || name == "pollScreen") && reads[name] {
			t.Errorf("background loop %s reaches a screen read: reads may only follow a key press", name)
		}
	}
}

// itemCopySites are the functions that have the game copy an item, each
// reached from a shortcut. The copy itself reads the clipboard once
// (overlay.TestCopyReadsOneItemPerKeyPress).
var itemCopySites = []string{"copyFromGame", "craftItemUnderCursor"}

// The app lends the clipboard to the game and takes it back in one place
// (internal/overlay/gamekeys.go), which checks at the moment of acting that it
// still may. Reading or writing it past that place brings the gaps back.
func TestClipboardIsUsedInOnePlace(t *testing.T) {
	for name, used := range appFuncs(t) {
		if slices.Contains(used, "Clipboard") {
			t.Errorf("%s uses the framework's clipboard: use overlay.CopyHoveredItem, TypeChatLine or WriteClipboard", name)
		}
		if (slices.Contains(used, "CopyHoveredItem") || slices.Contains(used, "CopyHoveredItemAside")) && !slices.Contains(itemCopySites, name) {
			t.Errorf("%s copies an item: check that only a key press reaches it, then list it in itemCopySites", name)
		}
	}
}

// The UI thread must not wait for a lock that is held by something waiting for
// the UI thread: rebinding the shortcuts holds overlayMu that way, and the
// price window's showings hold showing.
func TestUIThreadWaitsForNoLockOfItsCallers(t *testing.T) {
	calls := appFuncs(t)
	takes := map[string]bool{"overlayMu": true, "showing": true, "copying": true}
	for changed := true; changed; {
		changed = false
		for name, used := range calls {
			if !takes[name] && slices.ContainsFunc(used, func(u string) bool { return takes[u] && u != name }) {
				// Names shared with the framework's windows say nothing.
				if !slices.Contains([]string{"Show", "Hide", "Focus", "show", "hide", "close"}, name) {
					takes[name], changed = true, true
				}
			}
		}
	}
	for site, used := range onUIThread(t) {
		for _, name := range used {
			if takes[name] {
				t.Errorf("%s: %s can wait for a lock on the UI thread", site, name)
			}
		}
	}
}

// onUIThread lists what the function literals given to InvokeSync use.
func onUIThread(t *testing.T) map[string][]string {
	t.Helper()
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			body, literal := call.Args[0].(*ast.FuncLit)
			if !ok || !literal || fn.Sel.Name != "InvokeSync" {
				return true
			}
			site := fset.Position(call.Pos()).String()
			ast.Inspect(body, func(n ast.Node) bool {
				if x, ok := n.(*ast.SelectorExpr); ok {
					out[site] = append(out[site], x.Sel.Name)
				}
				return true
			})
			return true
		})
	}
	return out
}
