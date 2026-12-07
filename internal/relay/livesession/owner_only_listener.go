// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// ListenOwnerOnly listens on a Unix socket at path readable and writable by
// the current user only. The socket is created inside a fresh 0700
// directory, made 0600, and only then renamed to path, so it is never
// reachable with looser permissions. A path too long to bind, see
// [CheckSocketPath], is refused first. A leftover socket from a crashed
// bridge is replaced, but a socket another process still answers on is
// refused. Closing the listener removes path.
func ListenOwnerOnly(path string) (net.Listener, error) {
	if err := clearSocketPath(path); err != nil {
		return nil, err
	}
	private, err := os.MkdirTemp(filepath.Dir(path), ".live-")
	if err != nil {
		return nil, fmt.Errorf("create private socket directory: %w", err)
	}
	defer os.RemoveAll(private)
	listener, err := listenPrivately(filepath.Join(private, "s"))
	if err != nil {
		return nil, err
	}
	return publishSocket(listener, filepath.Join(private, "s"), path)
}

// listenPrivately binds the socket in the private directory and restricts
// it before it is published.
func listenPrivately(temporary string) (*net.UnixListener, error) {
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: temporary, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen for live-session offers: %w", err)
	}
	listener.SetUnlinkOnClose(false)
	if err := os.Chmod(temporary, 0600); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("protect live-session socket: %w", err)
	}
	return listener, nil
}

// publishSocket moves the restricted socket to its final path.
func publishSocket(listener *net.UnixListener, temporary, path string) (net.Listener, error) {
	if err := os.Rename(temporary, path); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("publish live-session socket: %w", err)
	}
	return unlinkingListener{UnixListener: listener, path: path}, nil
}

// unlinkingListener removes its published socket path when closed.
type unlinkingListener struct {
	*net.UnixListener
	path string
}

// Close removes the socket file, then stops listening.
func (listener unlinkingListener) Close() error {
	removeErr := os.Remove(listener.path)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	return errors.Join(removeErr, listener.UnixListener.Close())
}

// clearSocketPath refuses a path too long to bind and removes a stale socket
// at it.
func clearSocketPath(path string) error {
	if err := CheckSocketPath(path); err != nil {
		return err
	}
	return removeStaleSocket(path)
}

// removeStaleSocket deletes a socket nobody answers on and refuses one that
// a running bridge still serves.
func removeStaleSocket(path string) error {
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = conn.Close()
		return errors.New("another bridge already serves this live session")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale live-session socket: %w", err)
	}
	return nil
}
