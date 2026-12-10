package pob

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPlannerRoundTrip(t *testing.T) {
	dir := os.Getenv("OPENPOE2_POB_DIR")
	if dir == "" {
		t.Skip("set OPENPOE2_POB_DIR")
	}
	var c Client
	defer c.Close()
	raw, err := c.ExportPlanner(dir, "testdata/skills.xml")
	if err != nil {
		t.Fatal(err)
	}
	path, err := WritePlanner(filepath.Join(t.TempDir(), "BuildPlanner"), raw)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Name                              string
		Passives, Skills, Inventory_slots []json.RawMessage
	}
	if err = json.Unmarshal(data, &got); err != nil || got.Name != "skills" || len(got.Skills) == 0 || got.Passives == nil || got.Inventory_slots == nil {
		t.Fatalf("%s: %v", data, err)
	}
}
