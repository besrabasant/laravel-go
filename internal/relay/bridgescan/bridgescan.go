// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package bridgescan finds the running Agent Relay bridges of one
// installation and the process holding its watcher lock, read-only.
package bridgescan

// Bridge is one running relay:agent:proxy process.
type Bridge struct {
	PID int
	// Stale is true when the binary it runs was replaced on disk, so it
	// runs old code until it restarts.
	Stale bool
}

// Scanner lists bridges and lock holders. Adapter: [ProcScanner] on Linux.
type Scanner interface {
	Bridges(installationID string) ([]Bridge, error)
	LockHolder(lockPath string) (int, error)
}
