package app

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestEconomyPresetsPersist(t *testing.T) {
	meta := Meta{DataDir: t.TempDir()}
	svc := newEconomyService(meta.DataDir, nil)
	if got := svc.EconomyPresets(); len(got) != 0 {
		t.Fatal(got)
	}
	saved, err := svc.SaveEconomyPresets([]EconomyPreset{
		{Name: "  급등  징조 ", Category: "ritual", MinTraded: 100, Sort: "strength", Base: "median", Window: 3, Metric: "quantity"},
		{Name: "odd", Category: "nope", MinTraded: math.NaN(), Sort: "?", Base: "?", Window: 7, Metric: "?"},
		{Name: "급등 징조", Category: "runes"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []EconomyPreset{
		{Name: "급등 징조", Category: "runes", Sort: "value", Base: "divine", Window: 1, Metric: "value"},
		{Name: "odd", Category: "currency", Sort: "value", Base: "divine", Window: 1, Metric: "value"},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("%+v", saved)
	}
	// A restarted app reads the same list from disk.
	restarted := newEconomyService(meta.DataDir, nil)
	if got := restarted.EconomyPresets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestEconomyPresetLimits(t *testing.T) {
	svc := newEconomyService(t.TempDir(), nil)
	var list []EconomyPreset
	for i := range EconomyPresetLimit {
		list = append(list, EconomyPreset{Name: fmt.Sprint("p", i)})
	}
	if _, err := svc.SaveEconomyPresets(list); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveEconomyPresets(append(list, EconomyPreset{Name: "one too many"})); err == nil {
		t.Fatal("21 presets saved")
	}
	if got := svc.EconomyPresets(); len(got) != EconomyPresetLimit {
		t.Fatal("a refused save changed the stored list", len(got))
	}
	if _, err := svc.SaveEconomyPresets([]EconomyPreset{{Name: "   "}}); err == nil {
		t.Fatal("blank name saved")
	}
	long, err := svc.SaveEconomyPresets([]EconomyPreset{{Name: "가나다라마바사아자차카타파하가나다라마바사아자차카타파하가나다라마바사아자차카타파하"}})
	if err != nil || len([]rune(long[0].Name)) != economyPresetNameLimit {
		t.Fatal(long, err)
	}
	// A corrupt file reads as no presets instead of failing the panel.
	if err := os.WriteFile(economyPresetPath(svc), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := svc.EconomyPresets(); len(got) != 0 {
		t.Fatal(got)
	}
}
