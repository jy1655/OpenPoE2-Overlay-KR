package app

import (
	"testing"

	"poe2filter/internal/overlay"
	"poe2filter/internal/pob"
)

func TestLocalizePoBItem(t *testing.T) {
	catalog := func(wording string) overlay.Catalog {
		return overlay.Catalog{Stats: []overlay.StatGroup{{Entries: []overlay.StatEntry{
			{ID: "explicit.stat_3299347043", Type: "explicit", Text: wording},
		}}}}
	}
	english, korean := catalog("+# to maximum Life"), catalog("생명력 최대치 +#")
	item := &pob.ItemDetail{Name: "Old Band", BaseType: "Iron Ring", Mods: []pob.ItemMod{
		{Type: "fractured", Text: "+31 to maximum Life"},
		{Type: "explicit", Text: "+31 to maximum Life (while stationary)"},
		{Type: "implicit", Text: "+31 to maximum Life"},
	}}
	localizePoBItem(item, overlay.LocaleByLang("ko"), english, korean)
	if item.DisplayBase != "철제 반지" || item.DisplayName != "Old Band" || item.Mods[0].Text != "+31 to maximum Life" ||
		item.Mods[0].Display != "생명력 최대치 +31" || item.Mods[1].Display != "" || item.Mods[2].Display != "" {
		t.Fatalf("%+v", item)
	}
}
