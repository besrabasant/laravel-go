// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// autonomousWorkerClientName is the MCP client name of the watcher's own
// in-process inbox client, whose reads must never consume session notes.
const autonomousWorkerClientName = "agent-relay-autonomous-worker"

// noteCarryingTools are the relay tools whose results have note_for_agent.
var noteCarryingTools = []string{"read_inbox", "read_conversation", "send_message"}

// sessionNoteMiddleware adds pending session notes to the note_for_agent of
// the next successful relay tool result the open session receives, then
// removes them. It is installed only in bridges serving a user's session,
// never in reply-turn child bridges.
type sessionNoteMiddleware struct {
	journal sessionNotesJournal
}

// surfaceSessionNotes installs the middleware for the installation's notes.
func surfaceSessionNotes(server *mcp.Server, installationID string) {
	if autonomousWorkerDisabled() {
		return
	}
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		slog.Warn("session notes unavailable", "error", err)
		return
	}
	server.AddReceivingMiddleware(sessionNoteMiddleware{journal: sessionNotesJournal{path: files.sessionNotesPath}}.wrap)
}

// wrap runs the call and attaches pending notes to its result.
func (middleware sessionNoteMiddleware) wrap(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, request)
		call, isCall := request.(*mcp.CallToolRequest)
		toolResult, isTool := result.(*mcp.CallToolResult)
		if err != nil || !isCall || !isTool || !carriesNote(call, toolResult) {
			return result, err
		}
		return middleware.attach(toolResult), nil
	}
}

// carriesNote reports whether a successful call from the user's session
// returned a result with note_for_agent.
func carriesNote(call *mcp.CallToolRequest, result *mcp.CallToolResult) bool {
	if result.IsError || call.Params == nil || !slices.Contains(noteCarryingTools, call.Params.Name) {
		return false
	}
	session := call.Session
	return session == nil || session.InitializeParams() == nil || session.InitializeParams().ClientInfo == nil ||
		session.InitializeParams().ClientInfo.Name != autonomousWorkerClientName
}

// attach decodes the result first, so notes are taken only when they can
// be added.
func (middleware sessionNoteMiddleware) attach(result *mcp.CallToolResult) *mcp.CallToolResult {
	fields, ok := structuredFields(result)
	if !ok {
		return result
	}
	entries, err := middleware.journal.takeAll()
	if err != nil || len(entries) == 0 {
		return result
	}
	existing, _ := fields["note_for_agent"].(string)
	fields["note_for_agent"] = joinNotes(existing, notesText(entries))
	return replaceStructured(result, fields)
}

// structuredFields returns the result's structured content as an object.
func structuredFields(result *mcp.CallToolResult) (map[string]any, bool) {
	var fields map[string]any
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil || json.Unmarshal(encoded, &fields) != nil || fields == nil {
		return nil, false
	}
	return fields, true
}

// replaceStructured sets fields as the structured content and its JSON text.
func replaceStructured(result *mcp.CallToolResult, fields map[string]any) *mcp.CallToolResult {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return result
	}
	result.StructuredContent = fields
	text := &mcp.TextContent{Text: string(encoded)}
	if len(result.Content) == 0 {
		result.Content = []mcp.Content{text}
	} else {
		result.Content[0] = text
	}
	return result
}

// joinNotes appends note to an existing note_for_agent.
func joinNotes(existing, note string) string {
	if existing == "" {
		return note
	}
	return existing + " " + note
}
