package filter

import (
	"strings"
	"testing"
)

func TestQuickEditGenerateAndUndo(t *testing.T) {
	c := DefaultConfig()
	r := QuickRule{Base: "Iron Ring", Scope: "level", Level: 72, Action: "hide"}
	edit := func(undo bool) {
		t.Helper()
		if err := c.EditQuick(r, undo, "Quick"); err != nil {
			t.Fatal(err)
		}
		c.Normalize()
	}
	check := func(action string) {
		t.Helper()
		out, _ := GenerateDynamicFilterBlock(c, testSnapshot(), testBases, nil)
		if !strings.Contains(out, action+"\n    ItemLevel >= 72\n    BaseType == \"Iron Ring\"") {
			t.Fatal("missing scoped " + action)
		}
	}
	edit(false)
	check("Hide")
	r.Action = "show"
	edit(false)
	check("Show")
	edit(true)
	check("Hide")
	r.Action = "default"
	edit(false)
	if len(c.ItemGroups[0].QuickRules) != 0 {
		t.Fatal("default did not remove rule")
	}
	edit(true)
	check("Hide")
}
