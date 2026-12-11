package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const overlayServerName = "openpoe2-overlay-kr"

type clientServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// RegisterAIClient is invoked by the client-specific button in AI settings.
// The CLI owns its configuration. Never replace an unrelated registration.
func (s *AppService) RegisterAIClient(ctx context.Context, client string) string {
	program, prefix, err := findAICommand(client)
	if err != nil {
		return "missing"
	}
	s.mcpState.register.Lock()
	defer s.mcpState.register.Unlock()
	cfg, err := s.GetMCPConfig()
	if err != nil {
		return "failed"
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, program, append(slices.Clone(prefix), args...)...)
		// Work outside the game or checkout to avoid project-scoped client overrides.
		cmd.Dir = s.meta.DataDir
		hideClientConsole(cmd)
		return cmd
	}
	lookup := func() (*clientServer, error) {
		if client == "claude" {
			return claudeUserServer()
		}
		raw, err := command("mcp", "get", overlayServerName, "--json").Output()
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && bytes.Contains(exit.Stderr, []byte("No MCP server named '"+overlayServerName+"' found")) {
				return nil, nil
			}
			return nil, err
		}
		var entry struct {
			Enabled   bool         `json:"enabled"`
			Transport clientServer `json:"transport"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		if !entry.Enabled {
			return &clientServer{}, nil
		}
		return &entry.Transport, nil
	}
	entry, err := lookup()
	if err != nil {
		return "failed"
	}
	if entry == nil {
		args := []string{"mcp", "add"}
		if client == "claude" {
			args = append(args, "--scope", "user", "--transport", "stdio")
		}
		args = append(args, overlayServerName, "--", cfg.Command)
		// A concurrent registration can win. Inspect the resulting entry in either case.
		_ = command(append(args, cfg.Args...)...).Run()
		entry, err = lookup()
		if err != nil || entry == nil {
			return "failed"
		}
	}
	if entry.Type != "stdio" || !strings.EqualFold(filepath.Clean(entry.Command), filepath.Clean(cfg.Command)) || !slices.Equal(entry.Args, cfg.Args) {
		return "conflict"
	}
	if err := s.SetMCPEnabled(true); err != nil {
		return "stopped"
	}
	return "registered"
}

func claudeUserServer() (*clientServer, error) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		var err error
		dir, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	f, err := os.Open(filepath.Join(dir, ".claude.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var config struct {
		Servers map[string]clientServer `json:"mcpServers"`
	}
	if err := json.NewDecoder(f).Decode(&config); err != nil {
		return nil, err
	}
	entry, found := config.Servers[overlayServerName]
	if !found {
		return nil, nil
	}
	return &entry, nil
}
