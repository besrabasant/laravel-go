// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "errors"

// errSocketNotOwnerOnly refuses a socket another local user could have
// created or could also reach.
var errSocketNotOwnerOnly = errors.New("live-session socket is not an owner-only socket of the current user")

// SocketCheck confirms a Unix socket path is safe to send message text to:
// a socket owned by the current user, in a directory no other user can
// write. Adapter: [OwnerOnlySocket].
type SocketCheck interface {
	OwnerOnly(path string) error
}

// OwnerOnlySocket is the operating-system [SocketCheck].
type OwnerOnlySocket struct{}
