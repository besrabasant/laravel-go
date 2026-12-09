// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	// workingSessionPath is the registered working session (JSON,
	// owner-only). Only the user's relay:agent:working-session commands
	// write it; the watcher only reads it.
	workingSessionPath string
	// liveSessionPath is the registered live session (JSON, owner-only),
	// written only by the user's relay:agent:live-session commands.
	liveSessionPath string
	// liveOffersPath is the offer file a Claude session registered with the
	// watch-file channel follows (JSON lines, owner-only, no message text).
	liveOffersPath string
	// liveWatchLockPath is the lock a watch command holds while it follows
	// the offer file.
	liveWatchLockPath string
	// deliverySettingsPath holds the open-session-first settings (JSON,
	// owner-only), written only by the relay:agent:delivery commands.
	deliverySettingsPath string
	// sessionNotesPath holds notes for the open session (JSON, owner-only,
	// no message text) until a relay tool result surfaces them.
	sessionNotesPath string
	// fullSessionPath maps a directory and relay conversation to the
	// provider session full turns resume (JSON, owner-only).
	fullSessionPath string
	// socketDirectory holds the live-session sockets, see
	// [liveSocketDirectory]; installationID names them.
	socketDirectory string
	installationID  string
}

// liveSocketPath is the owner-only Unix socket on which the bridge whose
// stdio parent is the Claude process claudePID accepts forwarded live
// offers. Its name is short so the path stays within the socket limit.
//
// Example: /run/user/1000/agent-relay/3f9a0c1b2d4e-4242.sock
func (files autonomousWatcherFiles) liveSocketPath(claudePID int) string {
	return filepath.Join(files.socketDirectory, liveSocketName(files.installationID, claudePID))
}

// conversationLockPath is the turn lock of one relay conversation.
//
// Example: <cache>/agent-relay/watcher/<id>.conversation-9.lock
func (files autonomousWatcherFiles) conversationLockPath(conversation replydelivery.ConversationID) string {
	return strings.TrimSuffix(files.lockPath, ".lock") + ".conversation-" + strconv.FormatInt(int64(conversation), 10) + ".lock"
}

// newAutonomousWatcherFiles derives the watcher files for one installation.
// The state and session paths keep their historical names so existing
// deadlines and provider sessions still load.
//
// Example: <cache>/agent-relay/watcher/<id>.lock, <id>.lock.json,
// <id>.lock.json.sessions.json, <id>.turns.json, <id>.working-session.json,
// <id>.live-session.json, <id>.live-offers.jsonl, <id>.delivery.json, <id>.session-notes.json,
// <id>.full-sessions.json
func newAutonomousWatcherFiles(directory, installationID string) autonomousWatcherFiles {
	lockPath := filepath.Join(directory, installationID+".lock")
	return autonomousWatcherFiles{
		lockPath:             lockPath,
		statePath:            lockPath + ".json",
		sessionPath:          lockPath + ".json.sessions.json",
		journalPath:          filepath.Join(directory, installationID+".turns.json"),
		workingSessionPath:   filepath.Join(directory, installationID+".working-session.json"),
		liveSessionPath:      filepath.Join(directory, installationID+".live-session.json"),
		liveOffersPath:       filepath.Join(directory, installationID+".live-offers.jsonl"),
		liveWatchLockPath:    filepath.Join(directory, installationID+".live-watch.lock"),
		deliverySettingsPath: filepath.Join(directory, installationID+".delivery.json"),
		sessionNotesPath:     filepath.Join(directory, installationID+".session-notes.json"),
		fullSessionPath:      filepath.Join(directory, installationID+".full-sessions.json"),
		socketDirectory:      liveSocketDirectory(os.Getenv(runtimeDirectoryVariable), directory),
		installationID:       installationID,
	}
}

// prepareAutonomousWatcherFiles derives the installation's watcher files in
// the user cache directory, creates their directory, and refuses it unless
// it is the current user's own 0700 directory (a looser one is tightened).
// The delivery settings live in the user config directory instead.
func prepareAutonomousWatcherFiles(installationID string) (autonomousWatcherFiles, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return autonomousWatcherFiles{}, fmt.Errorf("find local cache directory: %w", err)
	}
	files := newAutonomousWatcherFiles(filepath.Join(cacheDir, "agent-relay", "watcher"), installationID)
	if err := os.MkdirAll(filepath.Dir(files.lockPath), 0700); err != nil {
		return files, fmt.Errorf("create autonomous watcher directory: %w", err)
	}
	if err := secureWatcherDirectory(filepath.Dir(files.lockPath)); err != nil {
		return files, err
	}
	return placeDeliverySettings(files)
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
	listing := inboxListingFor(bridge)
	ports := replydelivery.ReplyDeliveryPorts{
		RateLimits:   bridge.rateLimits,
		Inbox:        newSecureRelayInbox(session, listing),
		Reachability: newChildBridgeProbe(newChildBridgeCommand(bridge)),
		Launcher:     newProviderTurnLauncher(bridge),
		State:        newJSONDeliveryState(files.statePath),
		Journal:      newFileTurnJournal(files.journalPath, bridge.client, pinnedSenderNames{pins: bridge.roster}),
		Clock:        systemClock{},
		Sessions:     newProviderSessionGuard(bridge),
	}
	ports = withLiveDeliveryPorts(withWorkingSessionPorts(ports, bridge, files, listing), bridge, files, listing)
	return replydelivery.NewReplyDelivery(withOpenSessionFirstPorts(ports, bridge, files, listing))
}

// withWorkingSessionPorts adds the working-session ports only when the user
// enabled replies from the working session. The forker is added only for
// providers with a locked-down fork adapter (Claude), so others fall back to
// fresh turns.
func withWorkingSessionPorts(ports replydelivery.ReplyDeliveryPorts, bridge autonomousBridge, files autonomousWatcherFiles, listing *inboxListing) replydelivery.ReplyDeliveryPorts {
	if !bridge.replyFromWorkingSession {
		return ports
	}
	ports.WorkingSessions = newWorkingSessionFile(files.workingSessionPath, bridge.client)
	ports = withSenderProof(ports, bridge, listing)
	if forker, supported := newWorkingSessionForkLauncher(bridge); supported {
		ports.Forker = forker
	}
	return ports
}

// LiveOffersPath returns the offer file a Claude session registered with
// the watch-file channel follows, for example with tail -n0 -F.
func LiveOffersPath(installationID string) (string, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	return files.liveOffersPath, err
}

// LiveWatchLockPath returns the lock a watch command for installationID
// holds while it runs.
func LiveWatchLockPath(installationID string) (string, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	return files.liveWatchLockPath, err
}
