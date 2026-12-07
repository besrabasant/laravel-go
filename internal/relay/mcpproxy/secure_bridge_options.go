// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SecureBridgeOptions selects the optional host-side behaviour of a secure
// bridge. The zero value serves the relay tools only.
type SecureBridgeOptions struct {
	// Autonomous starts the background inbox watcher that runs reply turns.
	Autonomous bool
	// ReplyFromWorkingSession makes reply turns fork the agent's registered
	// working session and lists register_working_session and
	// clear_working_session. Off by default; set only by the user through
	// the bridge's --reply-from-working-session flag.
	ReplyFromWorkingSession bool
}

// addOptionalWorkingSessionTools lists the registration tools when the user
// enabled working-session replies, the provider can fork, and this bridge is
// not itself the child of a reply turn, which must never re-register.
// Without the opt-in the tools are not listed at all.
func addOptionalWorkingSessionTools(server *mcp.Server, bridge autonomousBridge) error {
	if !bridge.replyFromWorkingSession || autonomousWorkerDisabled() {
		return nil
	}
	if _, supported := forkProcessBuilders[bridge.client]; !supported {
		slog.Warn("provider cannot fork sessions; relay replies stay fresh turns", "client", bridge.client)
		return nil
	}
	files, err := prepareAutonomousWatcherFiles(bridge.installationID)
	if err != nil {
		return err
	}
	newWorkingSessionTools(newFileWorkingSessions(files.workingSessionPath, bridge.client)).addTo(server)
	return nil
}
