package overlay

import "testing"

func TestPriceStartKeepsOnlyRealChoices(t *testing.T) {
	s := DefaultSettings()
	s.PriceStart = map[string]string{"affixed": "quick-broad", "unique": "exact", "base": "cheap", "pets": "exact", "other": "quick"}
	s.Normalize()
	if len(s.PriceStart) != 1 || s.PriceStart["affixed"] != "quick-broad" {
		t.Fatalf("got %v", s.PriceStart)
	}
}
