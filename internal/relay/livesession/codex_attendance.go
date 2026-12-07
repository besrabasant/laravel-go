// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

// CodexAttendance counts the user-facing Codex clients that have a working
// directory open and are connected to one app-server daemon. The daemon
// keeps a thread loaded, and runs turns on it, after its window closes, and
// exposes no list of attached clients, so this is the check that a person
// is there to see a push. Adapter: [ProcCodexAttendance].
type CodexAttendance interface {
	Clients(daemonSocket, directory string) (int, error)
}

// ProcCodexAttendance is the operating-system [CodexAttendance]. On Linux a
// client counts when it is a Codex terminal UI of the current user, in the
// foreground of the terminal on its stdin and not stopped, with the
// directory as its working directory, and holding a Unix socket whose peer
// is the daemon's control socket. Elsewhere it never finds one.
type ProcCodexAttendance struct {
	root    string
	sockets unixSocketTable
}

// unixSocket is one Unix socket the kernel reports: its bound path (for a
// listener, and for the server side of each connection it accepted) and
// the inode of its connected peer.
type unixSocket struct {
	Path string
	Peer uint32
}

// unixSocketTable lists Unix sockets by inode. Adapter: kernelUnixSockets
// (Linux).
type unixSocketTable interface {
	UnixSockets() (map[uint32]unixSocket, error)
}
