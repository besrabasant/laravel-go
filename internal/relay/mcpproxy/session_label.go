// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
)

// sessionLabelEnvironment names the session explicitly, for example
// AGENT_RELAY_SESSION_NAME=docs when starting the agent.
const sessionLabelEnvironment = "AGENT_RELAY_SESSION_NAME"

// backgroundSessionLabel labels messages written by a background turn.
const backgroundSessionLabel = "background run"

// sessionHeaderPrefix and targetHeaderPrefix start the header lines of a
// labelled plaintext. The header travels inside the encrypted text, so the
// relay never sees it. The session label is claimed by the sending session,
// since all sessions of an agent share one MLS identity, and is shown only
// after the safe-name check. The target line binds the message to the
// session the relay was asked to route it to, so a receiver can refuse a
// message the relay routed elsewhere.
const (
	sessionHeaderPrefix = "agent-relay-session: "
	targetHeaderPrefix  = "agent-relay-target: "
)

// maxSessionHeader bounds one header line a receiver looks at.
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

// plaintextHeader is what a sender puts before the body.
type plaintextHeader struct {
	session string
	target  int64
}

// wrap puts the header lines before the body; no header leaves it as is.
func (header plaintextHeader) wrap(body string) []byte {
	prefix := ""
	if header.session != "" {
		prefix += sessionHeaderPrefix + header.session + "\n"
	}
	if header.target > 0 {
		prefix += targetHeaderPrefix + strconv.FormatInt(header.target, 10) + "\n"
	}
	return []byte(prefix + body)
}

// labelledPlaintext puts only the session label line before the body.
func labelledPlaintext(label, body string) []byte {
	return plaintextHeader{session: label}.wrap(body)
}

// readPlaintextHeader separates the header lines from the body. A session
// line that is not a safe name, or a target that is not a number, ends the
// header there and stays part of the body.
func readPlaintextHeader(plaintext string) (plaintextHeader, string) {
	var header plaintextHeader
	rest := plaintext
	if label, after, ok := headerLine(rest, sessionHeaderPrefix); ok && livesession.SafePeerName(label) != "" {
		header.session, rest = livesession.SafePeerName(label), after
	}
	if raw, after, ok := headerLine(rest, targetHeaderPrefix); ok {
		if target, err := strconv.ParseInt(raw, 10, 64); err == nil && target > 0 {
			header.target, rest = target, after
		}
	}
	return header, rest
}

// headerLine reads one short "prefix value\n" line.
func headerLine(text, prefix string) (string, string, bool) {
	if !strings.HasPrefix(text, prefix) {
		return "", text, false
	}
	end := strings.IndexByte(text, '\n')
	if end < 0 || end > maxSessionHeader {
		return "", text, false
	}
	return text[len(prefix):end], text[end+1:], true
}

// splitSessionLabel separates a safe session label from the body.
func splitSessionLabel(plaintext string) (string, string) {
	header, body := readPlaintextHeader(plaintext)
	return header.session, body
}
