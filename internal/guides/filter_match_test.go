package guides

import (
	"os"
	"slices"
	"testing"
)

func TestEquippedFilterMatch(t *testing.T) {
	xml, err := os.ReadFile("testdata/build_variants.xml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := FilterMatch(xml)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Bases, "Blackfire Crossbow") || slices.Contains(m.Bases, "Wooden Club") || !slices.Contains(m.Classes, "Crossbows") || !slices.Contains(m.Hide, "Tower Shields") || !slices.Contains(m.Hide, "Crest Shields") || slices.Contains(m.Hide, "Shields") || !slices.Contains(m.Stats, "#% increased Physical Damage") {
		t.Fatalf("%+v", m)
	}
}
