// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"errors"
	"net"
	"os"
	"syscall"
)

// errPeerNotCurrentUser refuses a connection from another user's process.
var errPeerNotCurrentUser = errors.New("live-session offer from another user")

// checkPeerCredentials uses SO_PEERCRED to accept only connections from
// processes running as the current effective user.
func checkPeerCredentials(conn net.Conn) error {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return errPeerNotCurrentUser
	}
	uid, err := peerUID(unixConn)
	if err != nil {
		return err
	}
	if uid != os.Geteuid() {
		return errPeerNotCurrentUser
	}
	return nil
}

// peerUID reads the connecting process's user ID from the kernel.
func peerUID(conn *net.UnixConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var credentials *syscall.Ucred
	var credErr error
	controlErr := raw.Control(func(fd uintptr) {
		credentials, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if err := errors.Join(controlErr, credErr); err != nil {
		return 0, err
	}
	return int(credentials.Uid), nil
}
