// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"encoding/binary"
	"fmt"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// sock_diag constants from linux/unix_diag.h; x/sys does not define them.
const (
	unixDiagShowName = 0x1 // UDIAG_SHOW_NAME
	unixDiagShowPeer = 0x4 // UDIAG_SHOW_PEER
	unixDiagName     = 0   // UNIX_DIAG_NAME attribute
	unixDiagPeer     = 2   // UNIX_DIAG_PEER attribute
	unixDiagMsgSize  = 16  // struct unix_diag_msg
	netlinkReplySize = 1 << 16
)

// kernelUnixSockets reads the table through NETLINK_SOCK_DIAG, the source
// ss uses: /proc/net/unix has no peer column.
type kernelUnixSockets struct{}

// UnixSockets dumps every Unix socket in this network namespace.
func (kernelUnixSockets) UnixSockets() (map[uint32]unixSocket, error) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, unix.NETLINK_SOCK_DIAG)
	if err != nil {
		return nil, fmt.Errorf("open sock_diag: %w", err)
	}
	defer unix.Close(fd)
	if err := unix.Sendto(fd, unixDiagDumpRequest(), 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return nil, fmt.Errorf("send sock_diag request: %w", err)
	}
	return readUnixDiagDump(fd)
}

// unixDiagDumpRequest is a netlink header and a unix_diag_req asking for
// every state with names and peers.
func unixDiagDumpRequest() []byte {
	request := make([]byte, unix.SizeofNlMsghdr+24)
	binary.NativeEndian.PutUint32(request[0:], uint32(len(request)))
	binary.NativeEndian.PutUint16(request[4:], unix.SOCK_DIAG_BY_FAMILY)
	binary.NativeEndian.PutUint16(request[6:], unix.NLM_F_REQUEST|unix.NLM_F_DUMP)
	body := request[unix.SizeofNlMsghdr:]
	body[0] = unix.AF_UNIX
	binary.NativeEndian.PutUint32(body[4:], 0xffffffff)
	binary.NativeEndian.PutUint32(body[12:], unixDiagShowName|unixDiagShowPeer)
	return request
}

// readUnixDiagDump reads reply datagrams until NLMSG_DONE.
func readUnixDiagDump(fd int) (map[uint32]unixSocket, error) {
	table := map[uint32]unixSocket{}
	buffer := make([]byte, netlinkReplySize)
	for {
		n, _, err := unix.Recvfrom(fd, buffer, 0)
		if err != nil {
			return nil, fmt.Errorf("read sock_diag reply: %w", err)
		}
		messages, err := syscall.ParseNetlinkMessage(buffer[:n])
		if err != nil {
			return nil, err
		}
		if done, err := addUnixDiagMessages(table, messages); done || err != nil {
			return table, err
		}
	}
}

// addUnixDiagMessages records each socket and reports the end of the dump.
func addUnixDiagMessages(table map[uint32]unixSocket, messages []syscall.NetlinkMessage) (bool, error) {
	for _, message := range messages {
		switch message.Header.Type {
		case unix.NLMSG_DONE:
			return true, nil
		case unix.NLMSG_ERROR:
			return true, fmt.Errorf("sock_diag refused the dump")
		}
		if len(message.Data) >= unixDiagMsgSize {
			inode := binary.NativeEndian.Uint32(message.Data[4:])
			table[inode] = parseUnixDiagAttributes(message.Data[unixDiagMsgSize:])
		}
	}
	return false, nil
}

// parseUnixDiagAttributes reads the name and peer attributes.
func parseUnixDiagAttributes(data []byte) unixSocket {
	var socket unixSocket
	for len(data) >= unix.SizeofRtAttr {
		length := int(binary.NativeEndian.Uint16(data[0:]))
		if length < unix.SizeofRtAttr || length > len(data) {
			break
		}
		socket.apply(binary.NativeEndian.Uint16(data[2:]), data[unix.SizeofRtAttr:length])
		data = data[min((length+3)&^3, len(data)):]
	}
	return socket
}

// apply records one sock_diag attribute: the bound name or the peer inode.
func (socket *unixSocket) apply(kind uint16, value []byte) {
	switch {
	case kind == unixDiagName:
		socket.Path = strings.TrimRight(string(value), "\x00")
	case kind == unixDiagPeer && len(value) >= 4:
		socket.Peer = binary.NativeEndian.Uint32(value)
	}
}
