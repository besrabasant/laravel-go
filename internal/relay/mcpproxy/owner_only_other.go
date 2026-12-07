// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !unix

package mcpproxy

import "os"

// secureWatcherDirectory only confirms a directory outside Unix: Windows
// has no Unix owner and mode bits, and the watcher directory lives in the
// user's own profile, protected by its ACLs.
func secureWatcherDirectory(path string) error {
	_, err := os.Stat(path)
	return err
}

// checkOwnerOnlyFile only confirms the file exists outside Unix, for the
// same reason. Live-session delivery is refused on Windows.
func checkOwnerOnlyFile(path string) error {
	_, err := os.Lstat(path)
	return err
}

// isOwnerOnlyDirectory reports false outside Unix, so live-session sockets
// stay in the watcher directory there.
func isOwnerOnlyDirectory(string) bool {
	return false
}
