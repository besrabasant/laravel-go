// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// fullTestBridge is a Claude bridge for installation install-1.
var fullTestBridge = autonomousBridge{client: relay.ClientClaude, relayURL: "https://relay.example", installationID: "install-1"}

// fullTestRequest is a request for conversation 9 from agent 12.
func fullTestRequest(t *testing.T, sessionID string) fullTurnRequest {
	message := replydelivery.Message{ID: 41, ConversationID: 9, Sender: 12}
	return fullTurnRequest{
		prompt: "prompt", directory: "/home/me/project", sessionID: sessionID,
		relay: newScopedChildBridgeCommand(fullTestBridge, message), scratch: filepath.Join(t.TempDir(), "mcp.json"),
	}
}

// TestCodexFullTurnUsesUserConfigWithScopedRelay checks the Codex command
// keeps the user's config and replaces only the relay server.
func TestCodexFullTurnUsesUserConfigWithScopedRelay(t *testing.T) {
	process, _ := codexFullTurn{}.process(fullTestRequest(t, "thread-7"))
	joined := strings.Join(process.arguments, " ")
	for _, forbidden := range []string{"--ignore-user-config", "--strict-config", "sandbox_mode", "--disable"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("full turn keeps relay-only lockdown %q: %s", forbidden, joined)
		}
	}
	if !strings.Contains(joined, `"--only-conversation=9"`) || !strings.Contains(joined, "resume thread-7 prompt") || process.directory != "/home/me/project" ||
		!strings.Contains(joined, `mcp_servers.agent-relay.env={AGENT_RELAY_AUTONOMOUS_CHILD="1"}`) {
		t.Fatalf("arguments = %s", joined)
	}
}

// TestClaudeFullTurnReplacesRelayEntry checks the generated MCP file keeps
// the user's servers, swaps agent-relay, and is passed with strict mode.
func TestClaudeFullTurnReplacesRelayEntry(t *testing.T) {
	userConfig := filepath.Join(t.TempDir(), ".claude.json")
	writeTestFile(t, userConfig, `{"mcpServers":{"docs":{"command":"docs"},"agent-relay":{"command":"old"}},"projects":{"/home/me/project":{"mcpServers":{"local":{"command":"local"}}}}}`)
	request := fullTestRequest(t, "")
	process, err := claudeFullTurn{userConfig: userConfig}.process(request)
	if err != nil {
		t.Fatal(err)
	}
	servers := readGeneratedServers(t, request.scratch)
	relayArgs, _ := json.Marshal(servers["agent-relay"])
	if servers["docs"] == nil || servers["local"] == nil || !strings.Contains(string(relayArgs), "--only-peer=12") {
		t.Fatalf("servers = %v", servers)
	}
	if !slices.Contains(process.arguments, "--strict-mcp-config") || slices.Contains(process.arguments, "--resume") {
		t.Fatalf("arguments = %v", process.arguments)
	}
}

// TestAntigravityFullTurnLeavesPlanModeAndSandbox checks the agy command.
func TestAntigravityFullTurnLeavesPlanModeAndSandbox(t *testing.T) {
	process, _ := antigravityFullTurn{}.process(fullTestRequest(t, "conv-3"))
	if slices.Contains(process.arguments, "--sandbox") || slices.Contains(process.arguments, "plan") || !slices.Contains(process.arguments, "conv-3") {
		t.Fatalf("arguments = %v", process.arguments)
	}
}

// TestFullSessionStoreRejectsOptionShapedIDs checks the stored session can
// never become a command-line option, and that forget drops it.
func TestFullSessionStoreRejectsOptionShapedIDs(t *testing.T) {
	store := fullSessionStore{path: filepath.Join(t.TempDir(), "full.json")}
	key := fullSessionKey{Directory: "/home/me/project", ConversationID: 9}
	if store.remember(key, "--dangerously-skip-permissions") == nil {
		t.Fatal("option-shaped session stored")
	}
	if err := store.remember(key, "3f1c2a4e-1111"); err != nil || store.lookup(key) != "3f1c2a4e-1111" {
		t.Fatalf("remember: %v", err)
	}
	_ = store.forget(key)
	if store.lookup(key) != "" {
		t.Fatal("forgotten session still found")
	}
}

// writeTestFile writes content to path or fails the test.
func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readGeneratedServers decodes the mcpServers of a generated config file.
func readGeneratedServers(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		MCPServers map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	return config.MCPServers
}
