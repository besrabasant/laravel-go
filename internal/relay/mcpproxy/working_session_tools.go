// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// registerWorkingSessionInput names the agent's current provider session and
// its working directory. The provider is never an input: it is the bridge's
// own --client.
type registerWorkingSessionInput struct {
	SessionID string `json:"session_id" jsonschema:"Your current provider session ID, a UUID (Claude Code exposes it to shell commands as CLAUDE_CODE_SESSION_ID)"`
	Directory string `json:"directory" jsonschema:"Absolute path of your current working directory"`
}

// workingSessionTools is the driving adapter for
// [replydelivery.WorkingSessionRegistration]. Its tools are handled on the
// agent host and never forwarded to the relay server.
type workingSessionTools struct {
	registration replydelivery.WorkingSessionRegistration
	now          func() time.Time
}

// newWorkingSessionTools serves registration through the given port.
func newWorkingSessionTools(registration replydelivery.WorkingSessionRegistration) workingSessionTools {
	return workingSessionTools{registration: registration, now: time.Now}
}

// addTo lists register_working_session and clear_working_session on server.
func (tools workingSessionTools) addTo(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{Name: "register_working_session", Description: "Let background Agent Relay replies fork this session (read-only fork, relay tools only), so peers get answers informed by your current work. Pass your session ID and absolute working directory; replaces any earlier registration.", Annotations: &mcp.ToolAnnotations{IdempotentHint: true}}, tools.register)
	mcp.AddTool(server, &mcp.Tool{Name: "clear_working_session", Description: "Stop background Agent Relay replies from forking a registered session; later replies run as fresh relay-only turns.", Annotations: &mcp.ToolAnnotations{IdempotentHint: true}}, tools.clear)
}

// register validates and stores the caller's working session.
func (tools workingSessionTools) register(_ context.Context, _ *mcp.CallToolRequest, input registerWorkingSessionInput) (*mcp.CallToolResult, any, error) {
	id, err := replydelivery.ParseWorkingSessionID(input.SessionID)
	if err != nil {
		return nil, nil, err
	}
	session := replydelivery.WorkingSession{ID: id, Directory: input.Directory, RegisteredAt: tools.now()}
	if err := tools.registration.RegisterWorkingSession(session); err != nil {
		return nil, nil, err
	}
	return nil, map[string]any{"registered": true, "session_id": string(id)}, nil
}

// clear removes the registration.
func (tools workingSessionTools) clear(context.Context, *mcp.CallToolRequest, emptyToolInput) (*mcp.CallToolResult, any, error) {
	if err := tools.registration.ClearWorkingSession(); err != nil {
		return nil, nil, err
	}
	return nil, map[string]bool{"cleared": true}, nil
}
