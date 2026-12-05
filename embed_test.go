package main

import (
	"testing"

	"poe2filter/internal/wellofsouls"
)

// The Well of Souls labels read the craft page's tables out of the embedded
// frontend, at the path the app looks for them.
func TestEmbeddedCraftTables(t *testing.T) {
	if _, err := wellofsouls.Load(frontend, "frontend/dist/craft/data"); err != nil {
		t.Fatal(err)
	}
}
