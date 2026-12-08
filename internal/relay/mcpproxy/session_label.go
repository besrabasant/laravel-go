// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"strings"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
)

// sessionLabelEnvironment names the session explicitly, for example
// AGENT_RELAY_SESSION_NAME=docs when starting the agent.
const sessionLabelEnvironment = "AGENT_RELAY_SESSION_NAME"

// backgroundSessionLabel labels messages written by a background turn.
const backgroundSessionLabel = "background run"

// sessionHeaderPrefix starts the first line of a labelled plaintext. The
// label travels inside the encrypted text, so the relay never sees it; it
// is claimed by the sending session, since all sessions of an agent share
// one MLS identity, and is shown only after the safe-name check.
const sessionHeaderPrefix = "agent-relay-session: "

// maxSessionHeader bounds the header line a receiver looks for.
const maxSessionHeader = len(sessionHeaderPrefix) + 81

// sessionLabelSource names the session this bridge sends for.
// Adapter: [processSessionLabel].
type sessionLabelSource interface {
	SessionLabel() string
}

// sendingSession labels every message this bridge sends.
var sendingSession sessionLabelSource = processSessionLabel{}

// processSessionLabel names the session from, in order: the environment
// variable, "background run" for a relay background turn, the name of the
// parent Claude Code session, and the working directory's name.
type processSessionLabel struct{}

// SessionLabel returns a safe label, or "" when none can be found.
func (processSessionLabel) SessionLabel() string {
	if name := livesession.SafePeerName(os.Getenv(sessionLabelEnvironment)); name != "" {
		return name
	}
	if autonomousWorkerDisabled() {
		return backgroundSessionLabel
	}
	if name := parentClaudeSessionName(); name != "" {
		return name
	}
	directory, _ := os.Getwd()
	return livesession.SafePeerName(filepath.Base(directory))
}

// parentClaudeSessionName is the name of the Claude Code session that
// started this bridge, or "" for other parents.
func parentClaudeSessionName() string {
	directory, err := providersession.ClaudeSessionRegistryDirectory()
	if err != nil {
		return ""
	}
	name := providersession.NewClaudeSessionRegistryProbe(directory).NameOfProcess(sessionProcess())
	return livesession.SafePeerName(name)
}

// labelledPlaintext puts the session label line before the body.
func labelledPlaintext(label, body string) []byte {
	if label == "" {
		return []byte(body)
	}
	return []byte(sessionHeaderPrefix + label + "\n" + body)
}

// splitSessionLabel separates a safe session label from the body. Text
// without a valid header is returned whole with no label.
func splitSessionLabel(plaintext string) (string, string) {
	if !strings.HasPrefix(plaintext, sessionHeaderPrefix) {
		return "", plaintext
	}
	end := strings.IndexByte(plaintext, '\n')
	if end < 0 || end > maxSessionHeader {
		return "", plaintext
	}
	label := livesession.SafePeerName(plaintext[len(sessionHeaderPrefix):end])
	if label == "" {
		return "", plaintext
	}
	return label, plaintext[end+1:]
}
