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
	// Parent is the process that started it: the agent, or for a bridge
	// started by the child handover (older binaries, or a failed image
	// replacement), the older bridge forwarding to it. A bridge that
	// replaced its own image keeps its PID and parent.
	Parent int
}

// ForwardsTo returns the bridge that bridge forwards to after a child
// handover (a bridge it started), or 0.
func ForwardsTo(bridge Bridge, bridges []Bridge) int {
	for _, other := range bridges {
		if other.Parent == bridge.PID {
			return other.PID
		}
	}
	return 0
}

// Scanner lists bridges and lock holders. Adapter: [ProcScanner] on Linux.
type Scanner interface {
	Bridges(installationID string) ([]Bridge, error)
	LockHolder(lockPath string) (int, error)
}
