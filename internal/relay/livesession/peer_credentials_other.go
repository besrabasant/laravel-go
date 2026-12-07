// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package livesession

import "net"

// checkPeerCredentials accepts every connection outside Linux. There the
// owner-only socket in the 0700 watcher directory and the per-start token
// are the protection: macOS and the BSDs offer peer credentials through
// different calls (LOCAL_PEERCRED, getpeereid) that this adapter does not
// use yet.
func checkPeerCredentials(net.Conn) error {
	return nil
}
