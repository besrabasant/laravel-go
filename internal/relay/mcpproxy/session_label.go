// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
)

// sessionLabelEnvironment names the session explicitly, for example
// AGENT_RELAY_SESSION_NAME=docs when starting the agent.
const sessionLabelEnvironment = "AGENT_RELAY_SESSION_NAME"

// backgroundSessionLabel labels messages written by a background turn.
const backgroundSessionLabel = "background run"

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
