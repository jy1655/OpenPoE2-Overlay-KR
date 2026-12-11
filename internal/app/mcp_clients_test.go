package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledAIClientRegistration(t *testing.T) {
	if os.Getenv("OPENPOE2_TEST_CLIENT_REGISTRATION") != "1" {
		t.Skip("requires installed Codex and Claude Code CLIs")
	}
	root := t.TempDir()
	for _, key := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR"} {
		dir := filepath.Join(root, key)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(key, dir)
	}
	t.Setenv("DISABLE_TELEMETRY", "1")
	s := newAppService(Meta{DataDir: root})
	t.Cleanup(s.stopMCP)
	for _, client := range []string{"codex", "claude"} {
		for attempt := 1; attempt <= 2; attempt++ {
			if got := s.RegisterAIClient(t.Context(), client); got != "registered" {
				t.Fatalf("%s registration attempt %d: %s", client, attempt, got)
			}
		}
	}
	if cfg, err := s.GetMCPConfig(); err != nil || !cfg.Running || !cfg.Enabled {
		t.Fatal("local MCP server unavailable after registration")
	}
	conflict := []byte(`{"mcpServers":{"openpoe2-overlay-kr":{"type":"stdio","command":"other","args":[]}}}`)
	path := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json")
	if err := os.WriteFile(path, conflict, 0600); err != nil {
		t.Fatal(err)
	}
	if got := s.RegisterAIClient(t.Context(), "claude"); got != "conflict" {
		t.Fatalf("expected name conflict, got %s", got)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(conflict) {
		t.Fatal("existing client entry overwritten")
	}
}
