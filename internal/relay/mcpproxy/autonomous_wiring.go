// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"path/filepath"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// autonomousWatcherFiles are the per-installation files in the user cache
// directory. Only the process holding lockPath writes the others.
type autonomousWatcherFiles struct {
	lockPath    string // Exclusive lock that elects one watcher per installation.
	statePath   string // Retry schedule (JSON, owner-only).
	sessionPath string // Provider session ID per relay conversation (JSON, owner-only).
	journalPath string // Last reply turns (JSON, owner-only, no message text).
}

// newAutonomousWatcherFiles derives the watcher files for one installation.
// The state and session paths keep their historical names so existing
// deadlines and provider sessions still load.
//
// Example: <cache>/agent-relay/watcher/<id>.lock, <id>.lock.json,
// <id>.lock.json.sessions.json, <id>.turns.json
func newAutonomousWatcherFiles(directory, installationID string) autonomousWatcherFiles {
	lockPath := filepath.Join(directory, installationID+".lock")
	return autonomousWatcherFiles{
		lockPath:    lockPath,
		statePath:   lockPath + ".json",
		sessionPath: lockPath + ".json.sessions.json",
		journalPath: filepath.Join(directory, installationID+".turns.json"),
	}
}

// systemClock is the production [replydelivery.Clock].
type systemClock struct{}

// Now returns the wall-clock time.
func (systemClock) Now() time.Time { return time.Now() }

// newAutonomousReplyDelivery plugs the bridge's adapters into the reply
// delivery core. The session is the watcher's in-process client of the
// secure forwarding server; the bridge already carries the restored
// provider sessions.
func newAutonomousReplyDelivery(session *mcp.ClientSession, bridge autonomousBridge, files autonomousWatcherFiles) (*replydelivery.ReplyDelivery, error) {
	return replydelivery.NewReplyDelivery(replydelivery.ReplyDeliveryPorts{
		Inbox:        newSecureRelayInbox(session),
		Reachability: newChildBridgeProbe(newChildBridgeCommand(bridge)),
		Launcher:     newProviderTurnLauncher(bridge),
		State:        newJSONDeliveryState(files.statePath),
		Journal:      newFileTurnJournal(files.journalPath, bridge.client),
		Clock:        systemClock{},
		Sessions:     newProviderSessionGuard(bridge),
	})
}
