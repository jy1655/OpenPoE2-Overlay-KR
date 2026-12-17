package app

import "testing"

func TestLootLogReadsCurrentNames(t *testing.T) {
	if s := lootLogStore(t.TempDir()); s.Rename == nil || s.Rename("Crimson Silver") != "Sanguar Oil" {
		t.Error("the loot log does not know 1.0.0c's renames")
	}
}
