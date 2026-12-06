// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// TestConfigureCodexPreservesOtherServersAndDoesNotPersistCredential protects existing settings and token secrecy.
func TestConfigureCodexPreservesOtherServersAndDoesNotPersistCredential(t *testing.T) {
	config, raw, info := configureCodexForTest(t)
	assertCodexMCPEntry(t, config)
	assertSecretAbsent(t, raw)
	assertPrivateFile(t, info)
}

// configureCodexForTest installs the relay bridge over an existing Codex server entry.
func configureCodexForTest(t *testing.T) (map[string]any, []byte, os.FileInfo) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	writeTestFile(t, path, "model = \"test-model\"\n\n[mcp_servers.other]\nurl = \"https://other.test/mcp\"\n")
	installCodexTestClient(t)
	return readCodexTestConfig(t, path)
}

// installCodexTestClient configures a fake token and the approved draft-suite bridge.
func installCodexTestClient(t *testing.T) {
	t.Helper()
	if _, err := ConfigureWithStore("codex", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-02", memoryCredentialStore{}, true); err != nil {
		t.Fatal(err)
	}
}

// readCodexTestConfig decodes TOML settings and returns file metadata for permission checks.
func readCodexTestConfig(t *testing.T, path string) (map[string]any, []byte, os.FileInfo) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := toml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return config, data, info
}

// assertCodexMCPEntry verifies the existing server survived and the relay uses the installed executable.
func assertCodexMCPEntry(t *testing.T, config map[string]any) {
	t.Helper()
	servers := config["mcp_servers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatal("existing Codex MCP server was removed")
	}
	entry := servers[serverName].(map[string]any)
	if entry["command"] != "/opt/agent-relay" {
		t.Fatalf("bridge command = %#v", entry["command"])
	}
}

// TestInvalidClientNameCannotLeakSecret ensures unknown client values fail before credential storage.
func TestInvalidClientNameCannotLeakSecret(t *testing.T) {
	store := memoryCredentialStore{}
	_, err := ConfigureWithStore("unknown", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-03", store, true)
	if err == nil || hasCredential(store, "install-03") {
		t.Fatalf("invalid client result = (%v, %q), want error and no token", err, store["install-03"])
	}
}
