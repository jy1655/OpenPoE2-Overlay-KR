package pob

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "--pob-worker" {
		if Worker(os.Args[2], os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestProtocol(t *testing.T) {
	var out bytes.Buffer
	err := serve(strings.NewReader("invalid\n{\"item\":\"a\\nb\"}\n"), &out, func(s Request) (*Result, error) { return &Result{BuildName: s.Item}, nil })
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&out)
	var bad, good reply
	if dec.Decode(&bad) != nil || bad.Error == "" || dec.Decode(&good) != nil || good.Result == nil || good.Result.BuildName != "a\nb" {
		t.Fatal(out.String())
	}
}
func TestSlotSelection(t *testing.T) {
	var layout slotLayout
	if err := json.Unmarshal([]byte(`{"activeSet":2,"slots":[{"name":"Weapon 1","weaponSet":1},{"name":"Weapon 1 Swap","weaponSet":2},{"name":"Ring 2"},{"name":"Ring 3"},{"name":"Ring 1"},{"name":"Helmet"}]}`), &layout); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(layout.candidates(), ","); got != "Helmet,Ring 1,Ring 2,Weapon 1 Swap,Weapon 1" {
		t.Fatal(got)
	}
}

func TestRingComparison(t *testing.T) {
	dir := os.Getenv("OPENPOE2_POB_DIR")
	if dir == "" {
		t.Skip("set OPENPOE2_POB_DIR")
	}
	path := filepath.Join("testdata", "empty.xml")
	hash := func() [32]byte {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return sha256.Sum256(b)
	}
	initial := hash()
	defer func() {
		if hash() != initial {
			t.Error("XML changed")
		}
		t.Logf("XML SHA-256 %x", initial)
	}()
	var c Client
	defer c.Close()
	var baseline float64
	for i, life := range []int{80, 25} {
		raw := fmt.Sprintf("Item Class: Rings\nRarity: Rare\nProbe Band\nIron Ring\n--------\nItem Level: 82\n--------\n+%d to maximum Life", life)
		res, err := c.Compare(dir, path, raw, "")
		if err != nil {
			t.Fatal(err)
		}
		if res.BuildName != "empty" || res.MainSkill == "" || len(res.Slots) != 2 || len(res.Warnings) != 0 {
			t.Fatalf("%+v", res)
		}
		for j, slot := range res.Slots {
			before, after := slot.Before.Life, slot.After.Life
			if i == 0 && j == 0 {
				baseline = before
			}
			if slot.Equipped != nil || slot.Name != fmt.Sprintf("Ring %d", j+1) || before != baseline || after-before != float64(life) {
				t.Fatalf("%+v", slot)
			}
			t.Logf("%s Life %.0f -> %.0f", slot.Name, before, after)
		}
	}
}

func TestEquippedRingDetails(t *testing.T) {
	dir := os.Getenv("OPENPOE2_POB_DIR")
	if dir == "" {
		t.Skip("set OPENPOE2_POB_DIR")
	}
	var c Client
	defer c.Close()
	const ring = "Item Class: Rings\nRarity: Rare\nNew Band\nIron Ring\n--------\nItem Level: 82\n--------\n+80 to maximum Life"
	r, err := c.Compare(dir, filepath.Join("testdata", "skills.xml"), ring, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Hovered == nil || r.Hovered.Name != "New Band" || r.Hovered.ItemLevel != 82 || len(r.Slots) != 2 {
		t.Fatalf("%+v", r)
	}
	left, right := r.Slots[0].Equipped, r.Slots[1].Equipped
	if left == nil || left.Name != "Left Band" || left.BaseType != "Iron Ring" || left.Rarity != "rare" || left.ItemLevel != 61 ||
		len(left.Mods) != 2 || left.Mods[0] != (ItemMod{Type: "implicit", Text: "Adds 1 to 4 Physical Damage to Attacks"}) ||
		left.Mods[1] != (ItemMod{Type: "explicit", Text: "+30 to maximum Life"}) {
		t.Fatalf("left ring: %+v", left)
	}
	if right == nil || right.BaseType != "Gold Ring" || right.Rarity != "normal" || right.ItemLevel != 40 {
		t.Fatalf("right ring: %+v", right)
	}
}

func TestComparisonWithoutModLineVariantCount(t *testing.T) {
	dir := os.Getenv("OPENPOE2_POB_DIR")
	if dir == "" {
		t.Skip("set OPENPOE2_POB_DIR")
	}
	fixtures, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	h, err := newHost()
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	if _, err = loadBuild(h, filepath.Join(fixtures, "skills.xml")); err != nil {
		t.Fatal(err)
	}
	raw, err := h.invoke("dofile", filepath.Join(fixtures, "legacy-item.lua"))
	if err != nil {
		t.Fatal(err)
	}
	var r Result
	if err = json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Slots) != 1 || r.Slots[0].After.Life-r.Slots[0].Before.Life != 50 {
		t.Fatalf("expected +50 Life replacing the equipped ring: %+v", r.Slots)
	}
	equipped := r.Slots[0].Equipped
	if equipped == nil || equipped.Name != "Left Band" || len(equipped.Mods) != 0 {
		t.Fatalf("expected basic ring details: %+v", equipped)
	}
}

func TestWorkerReloadAndRecovery(t *testing.T) {
	dir := os.Getenv("OPENPOE2_POB_DIR")
	if dir == "" {
		t.Skip("set OPENPOE2_POB_DIR")
	}
	xml, err := os.ReadFile("testdata/empty.xml")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "복사본.xml")
	if err = os.WriteFile(path, xml, 0600); err != nil {
		t.Fatal(err)
	}
	var c Client
	defer c.Close()
	const ring = "Item Class: Rings\nRarity: Rare\nProbe Band\nIron Ring\n--------\nItem Level: 82\n--------\n+80 to maximum Life"
	check := func(want float64) {
		t.Helper()
		r, err := c.Compare(dir, path, ring, "")
		if err != nil {
			t.Fatal(err)
		}
		if r.BuildName != "복사본" || len(r.Slots) != 2 || r.Slots[0].After.Life-r.Slots[0].Before.Life != want {
			t.Fatal(r)
		}
	}
	check(80)
	first := c.cmd
	for _, tc := range []struct{ item, warning string }{
		{ring + "\nUnknown test modifier", "unparsed: Unknown test modifier"},
		{"Item Class: Currency\nRarity: Currency\nExalted Orb", "unsupported"},
	} {
		r, err := c.Compare(dir, path, tc.item, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Slots) != 0 || len(r.Warnings) != 1 || r.Warnings[0] != tc.warning {
			t.Fatal(r)
		}
	}
	if c.cmd != first {
		t.Fatal("unchanged XML restarted worker")
	}
	// Enabling Molten Shrine adds 5% increased Life: the same +80 is now +84.
	if err = os.WriteFile(path, bytes.Replace(xml, []byte(`boolean="false"`), []byte(`boolean="true"`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	changed := c.modified.Add(2 * time.Second)
	if err = os.Chtimes(path, changed, changed); err != nil {
		t.Fatal(err)
	}
	check(84)
	if c.cmd == first {
		t.Fatal("worker reused after XML change")
	}
	if err = c.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Compare(dir, path, ring, ""); err == nil {
		t.Fatal("expected worker disconnect")
	}
	check(84)
}

func TestSkillList(t *testing.T) {
	var layout slotLayout
	err := json.Unmarshal([]byte(`{"defaultSkill":"2:1:B","skills":[{"id":"1:2:A","group":1,"active":2,"name":"Spark","label":"Mapping"},{"id":"2:1:B","group":2,"active":1,"name":"Frostbolt"}]}`), &layout)
	if err != nil {
		t.Fatal(err)
	}
	s := layout.selectSkill("1:2:A")
	if s.Name != "Spark" || s.Label != "Mapping" || s.Group != 1 || s.Active != 2 {
		t.Fatal(s)
	}
	for _, id := range []string{"", "removed"} {
		if s := layout.selectSkill(id); s.Name != "Frostbolt" {
			t.Fatal(s)
		}
	}
}

func TestWeaponSetsAndSkills(t *testing.T) {
	dir := os.Getenv("OPENPOE2_POB_DIR")
	if dir == "" {
		t.Skip("set OPENPOE2_POB_DIR")
	}
	var c Client
	defer c.Close()
	const raw = "Item Class: One Hand Maces\nRarity: Rare\nProbe Hammer\nWooden Club\n--------\n+40 to maximum Life\n50% increased Spell Damage"
	compare := func(id string) *Result {
		t.Helper()
		r, err := c.Compare(dir, filepath.Join("testdata", "skills.xml"), raw, id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := compare("")
	if r.MainSkill != "Frostbolt" || r.ItemClass == "" || len(r.Slots) != 4 {
		t.Fatalf("%+v", r)
	}
	for _, slot := range r.Slots {
		before, delta := r.Slots[0].Before.Life, 40.0
		if strings.Contains(slot.Name, "Swap") {
			before += 15
		}
		if slot.Name == "Weapon 1 Swap" {
			delta -= 15
			if slot.Equipped == nil || slot.Equipped.Name != "Old Hammer" || slot.Equipped.BaseType != "Wooden Club" {
				t.Fatalf("swap weapon: %+v", slot.Equipped)
			}
		} else if slot.Equipped != nil {
			t.Fatalf("%s unexpectedly occupied by %+v", slot.Name, slot.Equipped)
		}
		if slot.Before.Life != before || slot.After.Life-slot.Before.Life != delta || slot.After.DPS <= slot.Before.DPS {
			t.Fatal(slot)
		}
	}
	var spark string
	for _, s := range r.Skills {
		if s.Name == "Spark" {
			spark = s.ID
		}
	}
	if spark == "" {
		t.Fatal(r.Skills)
	}
	other := compare(spark)
	if other.MainSkill != "Spark" || other.Slots[0].Before.DPS <= 0 || r.Slots[0].Before.DPS <= 0 || other.Slots[0].Before.DPS == r.Slots[0].Before.DPS || other.Slots[0].After.DPS <= other.Slots[0].Before.DPS {
		t.Fatalf("%+v vs %+v", r, other)
	}
	if reset := compare(""); reset.Slots[0].Before.DPS != r.Slots[0].Before.DPS {
		t.Fatal(reset)
	}
	t.Logf("%s %.2f DPS, %s %.2f DPS; verified both hands in both sets", r.MainSkill, r.Slots[0].Before.DPS, other.MainSkill, other.Slots[0].Before.DPS)
}
