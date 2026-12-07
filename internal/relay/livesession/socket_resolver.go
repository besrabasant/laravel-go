// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

// SocketResolver turns a configured socket path into the owner-only socket
// to dial, following at most one symlink that the user owns. Adapter:
// [LinkedOwnerOnlySocket].
type SocketResolver interface {
	Resolve(path string) (string, error)
}

// LinkedOwnerOnlySocket is the operating-system [SocketResolver]. Codex
// publishes its daemon socket as $CODEX_HOME/app-server-control/
// app-server-control.sock, a symlink to the real socket in a per-user
// directory under the temporary directory; the link name stays stable
// across daemon restarts while the target changes.
type LinkedOwnerOnlySocket struct{}
