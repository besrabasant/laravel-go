// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// sentMessageReport is the send_message result the agent sees: the plain
// transcript line for the user, the note on showing it, and the stored
// message's identifiers for later tool calls. The relay's ciphertext,
// protocol version and delivery flags are left out.
type sentMessageReport struct {
	ID                int64  `json:"id"`
	ConversationID    int64  `json:"conversation_id"`
	IdempotencyKey    string `json:"idempotency_key"`
	CreatedAt         string `json:"created_at,omitempty"`
	TranscriptForUser string `json:"transcript_for_user"`
	NoteForAgent      string `json:"note_for_agent"`
}

// sentMessageSchema is the advertised send_message output schema, or nil
// when it cannot be derived.
func sentMessageSchema() *jsonschema.Schema {
	schema, err := jsonschema.For[sentMessageReport](nil)
	if err != nil {
		return nil
	}
	return schema
}

// reportSentMessage turns an accepted send into the agent's report and
// passes failures through unchanged.
func reportSentMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input encryptedSendInput, result *mcp.CallToolResult, err error) (*mcp.CallToolResult, error) {
	if err != nil || result == nil || result.IsError {
		return result, err
	}
	report := newSentMessageReport(input, result.StructuredContent)
	report.TranscriptForUser = sentTranscript(recipientNames(ctx, remote, crypto, input.ConversationID), input.Body)
	return report.applyTo(result)
}

// newSentMessageReport takes the relay's ID and creation time and the
// caller's conversation and key.
func newSentMessageReport(input encryptedSendInput, relayResult any) sentMessageReport {
	var stored struct {
		ID        int64  `json:"id"`
		CreatedAt string `json:"created_at"`
	}
	if encoded, err := json.Marshal(relayResult); err == nil {
		_ = json.Unmarshal(encoded, &stored)
	}
	return sentMessageReport{ID: stored.ID, ConversationID: input.ConversationID, IdempotencyKey: input.IdempotencyKey,
		CreatedAt: stored.CreatedAt, NoteForAgent: sentNote}
}

// applyTo replaces the result's structured content and its JSON text with
// the report, keeping any later warning text.
func (report sentMessageReport) applyTo(result *mcp.CallToolResult) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("encode send report: %w", err)
	}
	text := &mcp.TextContent{Text: string(encoded)}
	result.StructuredContent = report
	if len(result.Content) == 0 {
		result.Content = []mcp.Content{text}
		return result, nil
	}
	result.Content[0] = text
	return result, nil
}
