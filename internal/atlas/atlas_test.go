package atlas

import (
	"slices"
	"testing"
)

func TestTableLoads(t *testing.T) {
	tab := Load()
	if len(tab.Maps) < 80 {
		t.Fatalf("only %d maps", len(tab.Maps))
	}
	if tab.Source == "" || tab.License == "" || tab.Built == "" {
		t.Fatalf("provenance missing: %+v", tab)
	}
	seen := map[string]bool{}
	for _, m := range tab.Maps {
		if m.ID == "" || m.Name == "" {
			t.Errorf("map without id or name: %+v", m)
		}
		if seen[m.ID] {
			t.Errorf("%s twice", m.ID)
		}
		seen[m.ID] = true
		for _, b := range m.Bosses {
			for _, d := range b.Damage {
				if !slices.Contains([]string{Physical, Fire, Cold, Lightning, Chaos}, d) {
					t.Errorf("%s: %s: damage type %q", m.ID, b.Name, d)
				}
			}
		}
	}
}

func TestWaywardIsle(t *testing.T) {
	m, ok := Find("MapWaywardIsle")
	if !ok {
		t.Fatal("MapWaywardIsle not found")
	}
	if m.Name != "Wayward Isle" || m.KO != "다스리기 힘든 섬" {
		t.Errorf("names: %q %q", m.Name, m.KO)
	}
	if len(m.Biomes) == 0 || len(m.BiomesKO) != len(m.Biomes) {
		t.Errorf("biomes: %v %v", m.Biomes, m.BiomesKO)
	}
	if len(m.Bosses) == 0 || m.Bosses[0].Name != "Lord of the Pit" || m.Bosses[0].KO != "구덩이의 군주" {
		t.Fatalf("bosses: %+v", m.Bosses)
	}
	// The boss's skills deal fire (meteor), lightning and physical (bone storm).
	b := m.Bosses[0]
	for _, d := range []string{Fire, Lightning, Physical} {
		if !slices.Contains(b.Damage, d) {
			t.Errorf("damage %v lacks %s", b.Damage, d)
		}
	}
	if slices.Contains(b.Resists(), Physical) || len(b.Resists()) != len(b.Damage)-1 {
		t.Errorf("resists %v from damage %v", b.Resists(), b.Damage)
	}
}

func TestFindIsLenient(t *testing.T) {
	want, ok := Find("MapWaywardIsle")
	if !ok {
		t.Fatal("MapWaywardIsle not found")
	}
	for _, id := range []string{
		"MapWaywardIsle_NoBoss",
		"mapwaywardisle",
		" MapWaywardIsle ",
		"MapWaywardIsle_",
		"MapWaywardIsle_NoBoss_2",
	} {
		got, ok := Find(id)
		if !ok || got.ID != want.ID {
			t.Errorf("Find(%q) = %q, %v", id, got.ID, ok)
		}
	}
	for _, id := range []string{
		"", "G1_1", "G3_town", "MapHideoutCanal_Claimable", "HideoutFelled", "Map", "MapNoSuchPlace", "MapNoSuchPlace_NoBoss", "WaywardIsle",
	} {
		if m, ok := Find(id); ok {
			t.Errorf("Find(%q) = %q", id, m.ID)
		}
	}
}

func TestResists(t *testing.T) {
	b := Boss{Damage: []string{Physical, Cold, Chaos}}
	if got := b.Resists(); !slices.Equal(got, []string{Cold, Chaos}) {
		t.Errorf("resists %v", got)
	}
	if got := (Boss{}).Resists(); got != nil {
		t.Errorf("no damage: %v", got)
	}
}

// One PoE2DB page can hold several areas, and the game logs each under its own
// id: the maps 1.0.0c put back have their own names, the ids it pointed at
// another map have that map's, and the maps both belong to stay in the table.
func TestMapsOf100c(t *testing.T) {
	for id, want := range map[string][2]string{
		"MapCabaret": {"Cabaret", "카바레"}, "MapCloister": {"Cloister", "회랑"}, "MapBirdColony": {"Colony", "군락지"},
		"MapDomicile": {"Domicile", "주거지"}, "MapGhetto": {"Ghetto", "게토"}, "MapMausoleum": {"Mausoleum", "능묘"},
		"MapMezzanine": {"Mezzanine", "중층"}, "MapPlaza": {"Plaza", "대광장"}, "MapSeptic": {"Septic", "감염지"},
		"MapWharf": {"Wharf", "부두"},
		"MapTrail": {"Creek", "개울"}, "MapCreek": {"Creek", "개울"}, "MapOverlook": {"Vaal City", "바알 도시"}, "MapVaalCity": {"Vaal City", "바알 도시"},
		"MapPort": {"Port", "항만"}, "MapSeepage": {"Seepage", "누수"}, "MapBastille_NoBoss": {"Bastille", "방어탑"}, "MapEpitaph": {"Epitaph", "비문"},
	} {
		m, ok := Find(id)
		if !ok || m.Name != want[0] || m.KO != want[1] || len(m.Bosses) == 0 {
			t.Errorf("%s: %+v, want %v with a boss", id, m, want)
		}
	}
}
