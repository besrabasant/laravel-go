package enrollclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestConfigureAntigravityPreservesOtherServersAndProtectsToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"existing":{"serverUrl":"https://example.test/mcp"}}}`), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Configure("antigravity", "https://relay.example.test", "secret-value"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			URL     string            `json:"serverUrl"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if _, exists := config.Servers["existing"]; !exists {
		t.Fatal("existing MCP server was removed")
	}
	if got := config.Servers[serverName].Headers["Authorization"]; got != "Bearer secret-value" {
		t.Fatalf("Authorization header = %q", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %v, want 0600", info.Mode().Perm())
	}
}

func TestConfigureCodexPreservesOtherServers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("model = \"test-model\"\n\n[mcp_servers.other]\nurl = \"https://other.test/mcp\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Configure("codex", "https://relay.example.test", "secret-value"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := toml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	servers := config["mcp_servers"].(map[string]any)
	if _, exists := servers["other"]; !exists {
		t.Fatal("existing Codex MCP server was removed")
	}
	if !strings.Contains(string(data), "secret-value") {
		t.Fatal("Codex MCP credential was not installed")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %v, want 0600", info.Mode().Perm())
	}
}
