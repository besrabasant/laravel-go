// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"net"
	"path/filepath"
	"syscall"
	"testing"
)

// TestKernelSocketTableNamesTheServerPeer finds a client socket's peer and
// that peer's bound path, the link the attendance check relies on. The
// connection is accepted, as the daemon does.
func TestKernelSocketTableNamesTheServerPeer(t *testing.T) {
	path := filepath.Join(shortTempDir(t), "daemon.sock")
	client := acceptedClient(t, path)
	inode := clientInode(t, client)
	table, err := kernelUnixSockets{}.UnixSockets()
	if err != nil || table[table[inode].Peer].Path != path {
		t.Fatalf("peer of %d = %+v, %v", inode, table[table[inode].Peer], err)
	}
}

// acceptedClient listens on path and returns a client connection the
// listener has accepted; all of it closes when the test ends.
func acceptedClient(t *testing.T, path string) *net.UnixConn {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	client := closedAtEnd(t)(net.Dial("unix", path))
	closedAtEnd(t)(listener.Accept())
	return client.(*net.UnixConn)
}

// closedAtEnd fails the test on err, or closes conn when the test ends.
func closedAtEnd(t *testing.T) func(net.Conn, error) net.Conn {
	return func(conn net.Conn, err error) net.Conn {
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
}

// clientInode reads the socket inode of a connection.
func clientInode(t *testing.T, conn *net.UnixConn) uint32 {
	t.Helper()
	file, err := conn.File()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var stat syscall.Stat_t
	if err := syscall.Fstat(int(file.Fd()), &stat); err != nil {
		t.Fatal(err)
	}
	return uint32(stat.Ino)
}
