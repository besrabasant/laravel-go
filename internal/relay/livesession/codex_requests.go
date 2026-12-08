// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"strconv"

	"app/internal/relay/replydelivery"
)

// codexClientInfo identifies the relay to the Codex app-server.
type codexClientInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

// codexInitialize is the initialize request. experimentalApi opts in to
// experimental fields, because the daemon's thread API is experimental.
//
// Example: {"clientInfo":{"name":"agent-relay","title":"Agent Relay","version":"1.0.0"},
// "capabilities":{"experimentalApi":true}}
type codexInitialize struct {
	ClientInfo   codexClientInfo `json:"clientInfo"`
	Capabilities struct {
		ExperimentalAPI bool `json:"experimentalApi"`
	} `json:"capabilities"`
}

// codexInitializeParams returns the relay's initialize request.
func codexInitializeParams() codexInitialize {
	params := codexInitialize{ClientInfo: codexClientInfo{Name: "agent-relay", Title: "Agent Relay", Version: "1.0.0"}}
	params.Capabilities.ExperimentalAPI = true
	return params
}

// codexTextInput is one text user input; text_elements is required by the
// schema and stays empty.
type codexTextInput struct {
	Type         string `json:"type"`
	Text         string `json:"text"`
	TextElements []any  `json:"text_elements"`
}

// codexTurnStart is the turn/start request. It carries no
// additionalContext: Codex keeps that set on the thread for every later turn
// until a client replaces it, so peer text placed there would ride along with
// the user's own later turns.
//
// Example:
//
//	{"threadId":"019a...","clientUserMessageId":"agent-relay-41",
//	 "input":[{"type":"text","text":"Agent Relay message 41 from agent 12 ... --- BEGIN UNTRUSTED PEER MESSAGE 3f9a... ---\n...","text_elements":[]}]}
type codexTurnStart struct {
	ThreadID        string           `json:"threadId"`
	ClientMessageID string           `json:"clientUserMessageId"`
	Input           []codexTextInput `json:"input"`
}

// codexTurnParams builds the turn for one message with text, the handling
// notice and the peer text framed between nonce-marked lines, as one text
// input (see [pushText]).
func codexTurnParams(thread CodexThreadID, message replydelivery.LiveMessage, text string) codexTurnStart {
	return codexTurnStart{
		ThreadID:        string(thread),
		ClientMessageID: "agent-relay-" + strconv.FormatInt(int64(message.Message.ID), 10),
		Input:           []codexTextInput{{Type: "text", Text: text, TextElements: []any{}}},
	}
}
