package campaign

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutsManifest(t *testing.T) {
	m := Layouts()
	if m.Source == "" || m.License == "" || m.Commit == "" || m.Built == "" {
		t.Fatalf("provenance missing: %+v", m)
	}
	pictures, areas := 0, 0
	for id, e := range m.Areas {
		if _, _, ok := Find(id); !ok {
			t.Errorf("%s: not a guide area", id)
		}
		if e.Wiki == "" {
			t.Errorf("%s: no wiki page", id)
		}
		if len(e.Pictures) > 0 {
			areas++
		}
		for _, p := range e.Pictures {
			pictures++
			path := filepath.Join("..", "..", "frontend", "public", "layouts", id, p+".jpg")
			if _, err := os.Stat(path); err != nil {
				t.Errorf("%s %s: %v", id, p, err)
			}
		}
	}
	if areas < 60 || pictures < 200 {
		t.Fatalf("only %d pictures for %d areas", pictures, areas)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "frontend", "public", "layouts", "LICENSE.txt")); err != nil {
		t.Fatalf("licence beside the pictures: %v", err)
	}
	// Every guide area has its links.
	for _, act := range Load().Acts {
		for _, a := range act.Areas {
			if _, ok := m.Areas[a.ID]; !ok {
				t.Errorf("%s: not in layouts.json", a.ID)
			}
		}
	}
}

func TestLayoutOf(t *testing.T) {
	l, ok := LayoutOf("G1_2")
	if !ok || len(l.Pictures) < 2 || l.Page != "https://poe2db.tw/kr/Clearfell" || l.Wiki != "https://www.poe2wiki.net/wiki/Area:G1~2" || l.Legend == "" {
		t.Fatalf("Clearfell: %+v", l)
	}
	if l.Pictures[0].Path != "1" || l.Pictures[0].URL != "/layouts/G1_2/1.jpg" {
		t.Fatalf("first picture: %+v", l.Pictures[0])
	}
	// Clue paths in order: a branch right after its clue, "x" (any) last.
	var paths []string
	for _, p := range l.Pictures {
		paths = append(paths, p.Path)
	}
	if got := strings.Join(paths, " "); !strings.HasPrefix(got, "1 1_1 2") {
		t.Fatalf("order: %s", got)
	}
	// A town has no pictures but its page.
	if l, ok := LayoutOf("G1_town"); !ok || len(l.Pictures) != 0 || l.Legend != "" || l.Wiki == "" {
		t.Fatalf("town: %+v %v", l, ok)
	}
	if _, ok := LayoutOf("MapBluff"); ok {
		t.Fatal("a map in the campaign's layouts")
	}
}
