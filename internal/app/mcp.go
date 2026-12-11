package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"poe2filter/internal/collector"
	"poe2filter/internal/guides"
	"poe2filter/internal/invscan"
	"poe2filter/internal/localmcp"
)

type MCPCard struct {
	Item       string   `json:"item"`
	Base       string   `json:"base"`
	Prices     []string `json:"prices"`
	Impact     []string `json:"impact"`
	Comparison []string `json:"comparison"`
}

type mcpState struct {
	register sync.Mutex
	mu       sync.Mutex
	stop     func()
	card     MCPCard
}

func (s *AppService) startSavedMCP() {
	if !localmcp.Enabled(s.meta.DataDir) {
		return
	}
	s.mcpState.mu.Lock()
	defer s.mcpState.mu.Unlock()
	var err error
	s.mcpState.stop, err = localmcp.Start(s.meta.DataDir, false, s.mcpServer())
	if err != nil {
		log.Print("MCP startup failed")
	}
}

func (s *AppService) stopMCP() {
	st := &s.mcpState
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.stop != nil {
		st.stop()
		st.stop = nil
	}
}

func (s *AppService) SetMCPEnabled(enabled bool) error {
	st := &s.mcpState
	st.mu.Lock()
	defer st.mu.Unlock()
	if !enabled {
		if st.stop != nil {
			st.stop()
			st.stop = nil
		}
		return localmcp.Disable(s.meta.DataDir)
	}
	if st.stop != nil {
		return nil
	}
	var err error
	st.stop, err = localmcp.Start(s.meta.DataDir, true, s.mcpServer())
	return err
}

type MCPConfig struct {
	Enabled bool     `json:"enabled"`
	Running bool     `json:"running"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// This configuration is only exposed to the settings window.
func (s *AppService) GetMCPConfig() (MCPConfig, error) {
	exe, err := os.Executable()
	if err != nil {
		return MCPConfig{}, err
	}
	args := []string{"--mcp"}
	if s.meta.DataDir != DefaultDataDir() {
		dir, err := filepath.Abs(s.meta.DataDir)
		if err != nil {
			return MCPConfig{}, err
		}
		args = append(args, "--data", dir)
	}
	st := &s.mcpState
	st.mu.Lock()
	defer st.mu.Unlock()
	return MCPConfig{localmcp.Enabled(s.meta.DataDir), st.stop != nil, exe, args}, nil
}

// Only the rendered item's price rows, modifier labels and numeric comparison
// reach this boundary. Raw clipboard, trade listings and PoB build names stay out.
func (s *AppService) RememberMCPCard(card MCPCard) {
	card = MCPCard{safeText(card.Item), safeText(card.Base), safeLines(card.Prices), safeLines(card.Impact), safeLines(card.Comparison)}
	st := &s.mcpState
	st.mu.Lock()
	st.card = card
	st.mu.Unlock()
}

var privatePath = regexp.MustCompile(`(?:^|[\s=(])[/~][^\s]|[\pL\d_.-]+[/\\][\pL\d_.-]+|[\r\n\x00]`)

func safeText(text string) string {
	if len(text) > 2048 || privateLine.MatchString(text) || privatePath.MatchString(text) {
		return ""
	}
	return text
}
func safeLines(lines []string) []string {
	out := []string{}
	for _, line := range lines[:min(len(lines), 48)] {
		if s := safeText(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

type noArgs struct{}
type patchArgs struct {
	Query string `json:"query" jsonschema:"Word or phrase to find in locally cached patch notes"`
}
type regexArgs struct {
	Modifiers []string `json:"modifiers" jsonschema:"Modifier texts to match (use # for a number)"`
}
type ratesArgs struct {
	Unit   string `json:"unit,omitempty" jsonschema:"Trend unit: exalted (default), divine or chaos"`
	ItemID int    `json:"item_id,omitempty" jsonschema:"Optional economy catalog ID for cached history"`
}

func readTool[I any](server *mcp.Server, name, description string, read func(I) (any, error)) {
	tool := &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
	mcp.AddTool(server, tool, func(_ context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		value, err := read(in)
		if err != nil {
			return nil, nil, err
		}
		data, err := json.Marshal(value)
		if err != nil {
			return nil, nil, errors.New("data unavailable")
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
	})
}

func (s *AppService) mcpServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "openpoe2-overlay-kr", Version: s.meta.Version}, nil)
	card := func() MCPCard {
		st := &s.mcpState
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.card
	}
	readTool(server, "price_check", "Last displayed item, price summary and modifier impact.", func(noArgs) (any, error) {
		c := card()
		return map[string]any{"item": c.Item, "base": c.Base, "prices": c.Prices, "impact": c.Impact}, nil
	})
	readTool(server, "pob_comparison", "Displayed Path of Building comparison for the last item.", func(noArgs) (any, error) {
		c := card()
		return map[string]any{"item": c.Item, "base": c.Base, "comparison": c.Comparison}, nil
	})
	readTool(server, "stash_value", "Latest stash snapshot, including total value and top items.", func(noArgs) (any, error) {
		v := s.stashFeature.GetStashView()
		// A recorded public stash is available even if the game is closed.
		// scopeFor only reads the selected edition and league.
		cfg := s.GetOverlaySettings()
		if cfg.StashAccount != "" && !cfg.StashScreenOnly {
			var book stashBook
			data, err := os.ReadFile(scopeFor(s.overlayClient, cfg).file(s.meta.DataDir))
			if err == nil && json.Unmarshal(data, &book) == nil && len(book.History) > 0 {
				last := book.History[len(book.History)-1]
				if v.Message != "" || last.At >= v.At {
					v = tradeStashView(book, "ex", "", invscan.Grid{}, 0)
					v.At = last.At
				}
			}
		}
		if v.At == 0 || v.Message != "" {
			return nil, nil
		}
		items := []stashItem{}
		for _, i := range v.Items[:min(5, len(v.Items))] {
			if i.Name = safeText(i.Name); i.Name != "" {
				items = append(items, i)
			}
		}
		return map[string]any{"unit": safeText(v.Unit), "total": v.Total, "at": v.At, "unknown": v.Unknown, "items": items}, nil
	})
	readTool(server, "current_area", "Campaign guide or atlas information for the current area.", func(noArgs) (any, error) {
		v := s.campaignGuide.GetCampaignStatus()
		if v.Area != nil {
			return map[string]any{"area": v.Area.KO, "name": v.Area.Name, "act": v.ActKO, "notes": v.Area.Notes}, nil
		}
		if m := v.Map; m != nil {
			return map[string]any{"map": m.Name, "ko": m.KO, "biomes": m.BiomesKO, "bosses": m.Bosses}, nil
		}
		return nil, nil
	})
	readTool(server, "economy", "Latest exchange rates in exalted orbs and cached price trends by economy item ID.", func(in ratesArgs) (any, error) {
		out := map[string]any{}
		if snap := s.eng.Prices(); snap != nil {
			out["rates"] = snap.Rates
			out["generated_at"] = snap.GeneratedAt
		}
		league := s.eng.Config().LeagueName
		if in.ItemID > 0 {
			unit := in.Unit
			if unit == "" {
				unit = "exalted"
			}
			if unit != "exalted" && unit != "divine" && unit != "chaos" {
				return nil, errors.New("unknown currency unit")
			}
			out["unit"] = unit
			cache, ok := storedEconomy[collector.EconomySeries](economyPath(s.economy, league, fmt.Sprintf("%d-%s", in.ItemID, unit)))
			if ok && !cache.Updated.IsZero() {
				out["trend"] = cache.Data
				out["trend_at"] = cache.Updated
			}
		} else if cache, ok := storedEconomy[[]collector.EconomyItem](economyPath(s.economy, league, "catalog")); ok {
			ids := map[string]int{}
			for _, i := range cache.Data {
				if name := safeText(i.Name); name != "" {
					ids[name] = i.ID
				}
			}
			out["item_ids"] = ids
		}
		return out, nil
	})
	readTool(server, "modifier_regex", "Build a game search pattern matching any supplied modifier.", modifierRegex)
	readTool(server, "patch_search", "Search the Korean and English patch notes already opened in the app.", s.searchCachedPatches)
	return server
}

func modifierRegex(in regexArgs) (any, error) {
	if len(in.Modifiers) == 0 || len(in.Modifiers) > 32 {
		return nil, errors.New("supply 1 to 32 modifiers")
	}
	parts := []string{}
	for _, v := range in.Modifiers {
		v = strings.TrimSpace(v)
		if v == "" || safeText(v) == "" || strings.ContainsAny(v, "\"\\") {
			return nil, errors.New("invalid modifier")
		}
		parts = append(parts, strings.ReplaceAll(regexp.QuoteMeta(v), "#", `[0-9]+`))
	}
	pattern := `"` + strings.Join(parts, "|") + `"`
	if utf8.RuneCountInString(pattern) > guides.ShopRegexLimit {
		return nil, errors.New("pattern exceeds game search limit")
	}
	return pattern, nil
}

func (s *AppService) searchCachedPatches(in patchArgs) (any, error) {
	q := strings.ToLower(strings.TrimSpace(in.Query))
	if q == "" || len(q) > 240 {
		return nil, errors.New("enter a short search phrase")
	}
	paths, _ := filepath.Glob(filepath.Join(s.meta.DataDir, "guides", "doc-*.json"))
	type hit struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	hits := []hit{}
	for _, path := range paths {
		var doc guides.PatchDoc
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &doc) != nil {
			continue
		}
		for _, line := range doc.Lines {
			if strings.Contains(strings.ToLower(line.Text), q) && safeText(line.Text) != "" {
				hits = append(hits, hit{safeText(doc.Title), line.Text})
				if len(hits) == 30 {
					return hits, nil
				}
			}
		}
	}
	return hits, nil
}
