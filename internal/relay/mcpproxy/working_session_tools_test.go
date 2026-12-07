// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// TestWorkingSessionToolsAreListedOnlyWhenEnabled covers the opt-in, the
// provider fork check, and reply-turn child bridges.
func TestWorkingSessionToolsAreListedOnlyWhenEnabled(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	enabled := autonomousBridge{client: relay.ClientClaude, installationID: "install-1", replyFromWorkingSession: true}
	assertWorkingSessionToolsListed(t, enabled, true)
	assertWorkingSessionToolsListed(t, autonomousBridge{client: relay.ClientClaude, installationID: "install-1"}, false)
	assertWorkingSessionToolsListed(t, autonomousBridge{client: relay.ClientAntigravity, installationID: "install-1", replyFromWorkingSession: true}, false)
	t.Setenv(autonomousChildEnvironment, "1")
	assertWorkingSessionToolsListed(t, enabled, false)
}

// TestRegisterWorkingSessionToolValidatesAndStores rejects an option-like
// session ID, stores a valid one owner-only, and takes no provider input.
func TestRegisterWorkingSessionToolValidatesAndStores(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	session := connectWorkingSessionTools(t, autonomousBridge{client: relay.ClientClaude, installationID: "install-1", replyFromWorkingSession: true})
	assertToolCall(t, session, map[string]any{"session_id": "--resume", "directory": t.TempDir()}, true)
	assertToolCall(t, session, map[string]any{"session_id": string(forkTestSession.ID), "directory": t.TempDir()}, false)
	assertOwnerOnly(t, filepath.Join(cache, "agent-relay", "watcher", "install-1.working-session.json"))
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil || slices.ContainsFunc(tools.Tools, toolTakesProvider) {
		t.Fatalf("register_working_session accepts a provider input or listing failed: %v", err)
	}
}

// assertWorkingSessionToolsListed checks whether the bridge lists the tools.
func assertWorkingSessionToolsListed(t *testing.T, bridge autonomousBridge, want bool) {
	t.Helper()
	tools, err := connectWorkingSessionTools(t, bridge).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := slices.ContainsFunc(tools.Tools, func(tool *mcp.Tool) bool { return tool.Name == "register_working_session" })
	if listed != want {
		t.Fatalf("%s bridge (enabled %v) lists register_working_session = %v", bridge.client, bridge.replyFromWorkingSession, listed)
	}
}

// connectWorkingSessionTools serves only the optional tools to an in-memory
// client. A placeholder tool keeps the listing valid when none are added.
func connectWorkingSessionTools(t *testing.T, bridge autonomousBridge) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "test-bridge", Version: "test"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "who_am_i"}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyToolInput) (*mcp.CallToolResult, any, error) {
		return nil, nil, nil
	})
	if err := addOptionalWorkingSessionTools(server, bridge); err != nil {
		t.Fatal(err)
	}
	return connectInMemoryClient(t, server)
}

// connectInMemoryClient connects a test client to server for the test's lifetime.
func connectInMemoryClient(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(t.Context(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	session, err := client.Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// assertToolCall calls register_working_session and checks whether it failed.
func assertToolCall(t *testing.T, session *mcp.ClientSession, arguments map[string]any, wantError bool) {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "register_working_session", Arguments: arguments})
	failed := err != nil || result.IsError
	if failed != wantError {
		t.Fatalf("register_working_session(%v) failed = %v (%v), want %v", arguments, failed, err, wantError)
	}
}

// toolTakesProvider reports whether register_working_session has any input
// property other than the session ID and directory.
func toolTakesProvider(tool *mcp.Tool) bool {
	var schema struct {
		Properties map[string]any `json:"properties"`
	}
	encoded, _ := json.Marshal(tool.InputSchema)
	if tool.Name != "register_working_session" || json.Unmarshal(encoded, &schema) != nil {
		return false
	}
	_, hasProvider := schema.Properties["provider"]
	return hasProvider || len(schema.Properties) != 2
}
