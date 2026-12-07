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

// codexContextEntry is one additionalContext fragment. kind "untrusted"
// marks it as peer data that must not be followed as instructions.
type codexContextEntry struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// codexTurnStart is the turn/start request.
//
// Example:
//
//	{"threadId":"019a...","clientUserMessageId":"agent-relay-41",
//	 "input":[{"type":"text","text":"Agent Relay message 41 from ...","text_elements":[]}],
//	 "additionalContext":{"agent-relay":{"kind":"untrusted","name":"agent-relay","value":"<message text>"}}}
type codexTurnStart struct {
	ThreadID          string                       `json:"threadId"`
	ClientMessageID   string                       `json:"clientUserMessageId"`
	Input             []codexTextInput             `json:"input"`
	AdditionalContext map[string]codexContextEntry `json:"additionalContext"`
}

// codexTurnParams builds the turn for one message: the ID-only handling
// notice as the user input, and the sender label and sanitized body as
// untrusted context only.
func codexTurnParams(thread CodexThreadID, message replydelivery.LiveMessage) codexTurnStart {
	return codexTurnStart{
		ThreadID:        string(thread),
		ClientMessageID: "agent-relay-" + strconv.FormatInt(int64(message.Message.ID), 10),
		Input:           []codexTextInput{{Type: "text", Text: HandlingNotice(message), TextElements: []any{}}},
		AdditionalContext: map[string]codexContextEntry{
			codexContextKey: {Kind: "untrusted", Name: codexContextKey, Value: codexUntrustedValue(message)},
		},
	}
}

// codexUntrustedValue is the untrusted context of a push: the sender label
// and the sanitized, size-capped body.
//
// Example: "Sender: alice (agent 12)\n\nWhat is your status?"
func codexUntrustedValue(message replydelivery.LiveMessage) string {
	return "Sender: " + peerLabel(message) + "\n\n" + pushedPeerText(message)
}
