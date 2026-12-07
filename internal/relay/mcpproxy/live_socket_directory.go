// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// runtimeDirectoryVariable names the per-user runtime directory, whose short
// path suits Unix sockets.
const runtimeDirectoryVariable = "XDG_RUNTIME_DIR"

// liveSocketDirectory is where live-session sockets live: an agent-relay
// directory in the runtime directory when that is set, absolute, and the
// user's own 0700 directory, else the watcher directory. The bridge and the
// watcher derive it the same way, from their own environment.
//
// Example: /run/user/1000/agent-relay
func liveSocketDirectory(runtimeDirectory, watcherDirectory string) string {
	if filepath.IsAbs(runtimeDirectory) && isOwnerOnlyDirectory(runtimeDirectory) {
		return filepath.Join(runtimeDirectory, "agent-relay")
	}
	return watcherDirectory
}

// liveSocketName is a short socket name: a hash of the installation, so
// installations never share a socket, and the Claude process ID.
//
// Example: "3f9a0c1b2d4e-4242.sock"
func liveSocketName(installationID string, claudePID int) string {
	digest := sha256.Sum256([]byte(installationID))
	return hex.EncodeToString(digest[:6]) + "-" + strconv.Itoa(claudePID) + ".sock"
}

// prepareLiveSocketDirectory creates the socket directory for a bridge and
// accepts it only as the user's own 0700 directory.
func prepareLiveSocketDirectory(directory string) error {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create live-session socket directory: %w", err)
	}
	return secureWatcherDirectory(directory)
}
