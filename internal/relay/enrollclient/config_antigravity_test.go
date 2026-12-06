// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigureAntigravityStoresCredentialOutsideMCPConfig protects the bearer token from client settings.
func TestConfigureAntigravityStoresCredentialOutsideMCPConfig(t *testing.T) {
	config, raw, info, store := configureAntigravityForTest(t)
	assertAntigravityMCPEntry(t, config)
	assertSecretAbsent(t, raw)
	assertPrivateFile(t, info)
	assertAntigravityTokenStored(t, store)
}

// configureAntigravityForTest installs the bridge over a preexisting unrelated server entry.
func configureAntigravityForTest(t *testing.T) (map[string]any, []byte, os.FileInfo, memoryCredentialStore) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	writeTestFile(t, path, `{"mcpServers":{"existing":{"serverUrl":"https://example.test/mcp"}}}`)
	store := installAntigravityTestClient(t)
	config, data, info := readAntigravityTestConfig(t, path)
	return config, data, info, store
}

// installAntigravityTestClient configures a fake credential and approved draft-suite bridge.
func installAntigravityTestClient(t *testing.T) memoryCredentialStore {
	t.Helper()
	store := memoryCredentialStore{}
	if _, err := ConfigureWithStore("antigravity", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-01", store, true); err != nil {
		t.Fatal(err)
	}
	return store
}

// assertAntigravityTokenStored verifies the secret was kept in its credential store, not client config.
func assertAntigravityTokenStored(t *testing.T, store memoryCredentialStore) {
	t.Helper()
	if token := store["install-01"]; token != "secret-value" {
		t.Fatalf("credential store token = %q", token)
	}
}

// readAntigravityTestConfig decodes the MCP map and returns its protected file metadata.
func readAntigravityTestConfig(t *testing.T, path string) (map[string]any, []byte, os.FileInfo) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return config, data, info
}

// assertAntigravityMCPEntry verifies the client kept other servers and installed the draft opt-in.
func assertAntigravityMCPEntry(t *testing.T, config map[string]any) {
	t.Helper()
	servers := config["mcpServers"].(map[string]any)
	if _, ok := servers["existing"]; !ok {
		t.Fatal("existing MCP server was removed")
	}
	entry := servers[serverName].(map[string]any)
	if entry["command"] != "/opt/agent-relay" || len(entry["args"].([]any)) != 7 {
		t.Fatalf("MCP entry = %+v", entry)
	}
	if entry["args"].([]any)[6] != "--allow-experimental-pq-mls" {
		t.Fatalf("draft opt-in was not installed: %+v", entry["args"])
	}
}

// assertSecretAbsent ensures a bearer token never enters an MCP configuration file.
func assertSecretAbsent(t *testing.T, data []byte) {
	t.Helper()
	if strings.Contains(string(data), "secret-value") {
		t.Fatal("bearer token was written to the MCP config")
	}
}

// assertPrivateFile verifies local agent settings are readable only by their owner.
func assertPrivateFile(t *testing.T, info os.FileInfo) {
	t.Helper()
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions = %v, want 0600", info.Mode().Perm())
	}
}

// writeTestFile creates a private test fixture and fails with its underlying filesystem error.
func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}
