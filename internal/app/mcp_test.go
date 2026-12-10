package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"poe2filter/internal/engine"
)

func TestMCPToolSurface(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := newAppService(Meta{DataDir: t.TempDir(), Version: "test"})
	s.eng = engine.New(engine.Options{Dir: s.meta.DataDir})
	s.RememberMCPCard(MCPCard{
		Item:       "Ring",
		Prices:     []string{"2 divine", "seller: fixture-secret", "POESESSID=fixture-secret"},
		Impact:     []string{"Armour 1.5×"},
		Comparison: []string{"DPS +20", `D:\fixture-secret\build.xml`},
	})
	s.stashFeature.stash.view = StashView{At: 1, Total: 10, Unit: "ex", Items: []stashItem{{"Orb", 2, 10}}, Tabs: []stashItem{{Name: "fixture-secret"}}}
	s.campaignGuide.campaignArea.Store("G3_3")
	history := economyPath(s.economy, s.eng.Config().LeagueName, "17-divine")
	if err := os.MkdirAll(filepath.Dir(history), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(history, []byte(`{"data":{"week":1.25},"updated":"2026-12-10T00:00:00Z"}`), 0600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.meta.DataDir, "guides")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "doc-community-example.json"), []byte(`{"title":"Release","lines":[{"text":"Armour increased"},{"text":"Armour seller: fixture-secret"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	server, client := mcp.NewInMemoryTransports()
	ss, err := s.mcpServer().Connect(ctx, server, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, client, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tools, err := c.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		args     map[string]any
		want     string
		required string
	}{
		"price_check":    {nil, "2 divine", ""},
		"pob_comparison": {nil, "DPS +20", ""},
		"stash_value":    {nil, "Orb", ""},
		"current_area":   {nil, "Jungle Ruins", ""},
		"economy":        {map[string]any{"item_id": 17, "unit": "divine"}, `"week":1.25`, ""},
		"patch_search":   {map[string]any{"query": "armour"}, "Armour increased", "query"},
		"modifier_regex": {map[string]any{"modifiers": []string{"+# 최대 생명력"}}, "[0-9]+", "modifiers"},
	}
	if len(tools.Tools) != len(cases) {
		t.Fatal("unexpected tool count")
	}
	for _, tool := range tools.Tools {
		tc, ok := cases[tool.Name]
		if !ok || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("unexpected tool %s", tool.Name)
		}
		schema, _ := json.Marshal(tool.InputSchema)
		var spec struct {
			Type     string
			Required []string
		}
		if err := json.Unmarshal(schema, &spec); err != nil || spec.Type != "object" || strings.Join(spec.Required, ",") != tc.required {
			t.Fatalf("bad schema for %s: %s", tool.Name, schema)
		}
		got, err := c.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name, Arguments: tc.args})
		if err != nil || got.IsError {
			t.Fatalf("%s failed: %v", tool.Name, err)
		}
		value := got.Content[0].(*mcp.TextContent).Text
		if !strings.Contains(value, tc.want) || strings.Contains(value, "fixture-secret") {
			t.Fatalf("%s returned an unexpected projection", tool.Name)
		}
	}
	for _, input := range []string{"POESESSID=fixture-secret", "seller: fixture-secret", "accountName=fixture-secret", `C:\fixture-secret\file`, "/home/fixture-secret/file", "someone#1234"} {
		if safeText(input) != "" {
			t.Error("private input passed through")
		}
	}
}
