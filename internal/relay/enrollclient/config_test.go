// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/relay"

	"github.com/pelletier/go-toml/v2"
)

type memoryCredentialStore map[string]string

func (store memoryCredentialStore) Set(account, token string) error {
	store[account] = token
	return nil
}

func (store memoryCredentialStore) Get(account string) (string, error) {
	token, ok := store[account]
	if !ok {
		return "", ErrCredentialNotFound
	}
	return token, nil
}

func (store memoryCredentialStore) Delete(account string) error {
	delete(store, account)
	return nil
}

func TestConfigureAntigravityStoresCredentialOutsideMCPConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"existing":{"serverUrl":"https://example.test/mcp"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := memoryCredentialStore{}

	id, err := ConfigureWithStore("antigravity", "https://relay.example.test", "secret-value", "/opt/agent-relay", "-install-01", store, true)
	if err != nil {
		t.Fatal(err)
	}
	if id != "-install-01" {
		t.Fatalf("installation ID = %q", id)
	}
	if token, err := LoadToken(store, id); err != nil || token != "secret-value" {
		t.Fatalf("LoadToken() = (%q, %v)", token, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
			URL     string   `json:"serverUrl"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if _, exists := config.Servers["existing"]; !exists {
		t.Fatal("existing MCP server was removed")
	}
	entry := config.Servers[serverName]
	if entry.Command != "/opt/agent-relay" || entry.URL != "" || len(entry.Args) != 7 {
		t.Fatalf("MCP bridge config = %+v", entry)
	}
	if entry.Args[3] != "--installation-id=-install-01" {
		t.Fatalf("installation ID was not configured as an option value: %v", entry.Args)
	}
	if entry.Args[4] != "--client" || entry.Args[5] != "antigravity" {
		t.Fatalf("client type was not configured in bridge args: %v", entry.Args)
	}
	if entry.Args[6] != "--allow-experimental-pq-mls" {
		t.Fatalf("draft MLS opt-in was not configured in bridge args: %v", entry.Args)
	}
	if strings.Contains(string(data), "secret-value") {
		t.Fatal("bearer token was written to the MCP config")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %v, want 0600", info.Mode().Perm())
	}
}

func TestConfigureCodexPreservesOtherServersAndDoesNotPersistCredential(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("model = \"test-model\"\n\n[mcp_servers.other]\nurl = \"https://other.test/mcp\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := memoryCredentialStore{}
	if _, err := ConfigureWithStore("codex", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-02", store, true); err != nil {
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
	if strings.Contains(string(data), "secret-value") {
		t.Fatal("bearer token was written to the Codex config")
	}
	bridge := servers[serverName].(map[string]any)
	if bridge["command"] != "/opt/agent-relay" {
		t.Fatalf("bridge command = %#v", bridge["command"])
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %v, want 0600", info.Mode().Perm())
	}
}

func TestUnsupportedClientDoesNotLeaveCredentialBehind(t *testing.T) {
	store := memoryCredentialStore{}
	if _, err := ConfigureWithStore("unknown", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-03", store, true); err == nil {
		t.Fatal("ConfigureWithStore() unexpectedly succeeded")
	}
	if _, ok := store["install-03"]; ok {
		t.Fatal("failed configuration left a credential in the store")
	}
}

func TestConfigureRequiresExplicitDraftMLSOptIn(t *testing.T) {
	store := memoryCredentialStore{}
	if _, err := ConfigureWithStore("codex", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-04", store, false); err == nil {
		t.Fatal("ConfigureWithStore() accepted draft MLS without explicit opt-in")
	}
	if _, exists := store["install-04"]; exists {
		t.Fatal("refused draft MLS configuration wrote a credential")
	}
}

func TestReenrollmentReplacesTokenAndPreservesInstallationIdentity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	store := memoryCredentialStore{}
	if _, err := ConfigureWithStore("codex", "https://relay.example.test", "old-token", "/opt/agent-relay", "install-old", store, true); err != nil {
		t.Fatal(err)
	}
	installationID, err := ConfigureWithStore("codex", "https://relay.example.test", "new-token", "/opt/agent-relay", "install-new", store, true)
	if err != nil {
		t.Fatal(err)
	}
	if installationID != "install-old" {
		t.Fatalf("re-enrollment installation ID = %q, want stable MLS identity", installationID)
	}
	if store["install-old"] != "new-token" {
		t.Fatal("replacement credential was not retained")
	}
	if _, exists := store["install-new"]; exists {
		t.Fatal("unused replacement installation ID left a credential behind")
	}
	registry, err := readInstallations(installationRegistryPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if registry["codex"] != "install-old" {
		t.Fatalf("registered Codex installation = %q, want preserved MLS identity", registry["codex"])
	}
}

func TestFailedReenrollmentRestoresPreviousCredential(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	registryPath := installationRegistryPath(home)
	if err := os.MkdirAll(filepath.Dir(registryPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(registryPath, []byte(`{"codex":"install-old"}`), 0600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("invalid = ["), 0600); err != nil {
		t.Fatal(err)
	}
	store := memoryCredentialStore{"install-old": "old-token"}
	if _, err := ConfigureWithStore("codex", "https://relay.example.test", "new-token", "/opt/agent-relay", "install-new", store, true); err == nil {
		t.Fatal("ConfigureWithStore() unexpectedly succeeded with an invalid client config")
	}
	if store["install-old"] != "old-token" {
		t.Fatal("failed re-enrollment did not restore the previous credential")
	}
	if _, exists := store["install-new"]; exists {
		t.Fatal("failed re-enrollment left the unused credential behind")
	}
}

func TestInstallationIDForClientUsesTheLocalRegistry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	registry := installationRegistryPath(home)
	if err := os.MkdirAll(filepath.Dir(registry), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(registry, []byte(`{"codex":"codex-installation-01"}`), 0600); err != nil {
		t.Fatal(err)
	}

	installationID, err := InstallationIDForClient("codex")
	if err != nil {
		t.Fatal(err)
	}
	if installationID != "codex-installation-01" {
		t.Fatalf("InstallationIDForClient() = %q", installationID)
	}
	if _, err := InstallationIDForClient("claude"); err == nil {
		t.Fatal("InstallationIDForClient() accepted a client without a local registration")
	}
}

func TestLoadTokenRejectsInvalidInstallationIDBeforeStoreAccess(t *testing.T) {
	if _, err := LoadToken(memoryCredentialStore{}, "bad id"); err == nil {
		t.Fatal("LoadToken() unexpectedly accepted an invalid installation ID")
	}
}

func TestInstallSkillUsesEachClientsGlobalSkillDirectory(t *testing.T) {
	for client, directory := range map[relay.AgentClient]string{
		relay.ClientCodex:       ".codex/skills/agent-relay",
		relay.ClientClaude:      ".claude/skills/agent-relay",
		relay.ClientAntigravity: ".gemini/config/skills/agent-relay",
	} {
		t.Run(string(client), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			if err := InstallSkill(client); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, filepath.FromSlash(directory), "SKILL.md")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "check `read_inbox` at the beginning of each work turn") {
				t.Fatal("installed skill does not request automatic inbox checks")
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0600 {
				t.Fatalf("skill permissions = %v, want 0600", info.Mode().Perm())
			}
		})
	}
}
