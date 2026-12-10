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
	err := serve(strings.NewReader("invalid\n{\"item\":\"a\\nb\"}\n"), &out, func(s string) (*Result, error) { return &Result{BuildName: s}, nil })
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
	if got := strings.Join(layout.candidates(), ","); got != "Helmet,Ring 1,Ring 2,Weapon 1 Swap" {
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
		res, err := c.Compare(dir, path, raw)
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
			if slot.Name != fmt.Sprintf("Ring %d", j+1) || before != baseline || after-before != float64(life) {
				t.Fatalf("%+v", slot)
			}
			t.Logf("%s Life %.0f -> %.0f", slot.Name, before, after)
		}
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
		r, err := c.Compare(dir, path, ring)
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
		r, err := c.Compare(dir, path, tc.item)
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
	if _, err = c.Compare(dir, path, ring); err == nil {
		t.Fatal("expected worker disconnect")
	}
	check(84)
}
