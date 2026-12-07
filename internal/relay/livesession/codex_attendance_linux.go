// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// errAttendanceTarget refuses a daemon socket or directory that is not an
// absolute path, so an empty value can never match.
var errAttendanceTarget = errors.New("Codex attendance needs absolute daemon socket and directory paths")

// NewProcCodexAttendance reads the live process and socket tables.
func NewProcCodexAttendance() ProcCodexAttendance {
	return ProcCodexAttendance{root: "/proc", sockets: kernelUnixSockets{}}
}

// Clients counts the qualifying Codex windows. Processes that vanish or
// cannot be read do not count.
func (attendance ProcCodexAttendance) Clients(daemonSocket, directory string) (int, error) {
	if !filepath.IsAbs(daemonSocket) || !filepath.IsAbs(directory) {
		return 0, errAttendanceTarget
	}
	table, err := attendance.sockets.UnixSockets()
	if err != nil {
		return 0, err
	}
	window := codexWindowTest{directory: filepath.Clean(directory), daemon: filepath.Clean(daemonSocket), table: table}
	return window.count(attendance.root)
}

// count reports how many processes under root pass the window test.
func (window codexWindowTest) count(root string) (int, error) {
	entries, err := os.ReadDir(root)
	count := 0
	for _, entry := range entries {
		if window.matches(filepath.Join(root, entry.Name())) {
			count++
		}
	}
	return count, err
}

// codexWindowTest holds what one process is checked against.
type codexWindowTest struct {
	directory string
	daemon    string
	table     map[uint32]unixSocket
}

// matches checks owner, command line, foreground state, working directory,
// and the daemon connection of the process directory.
func (window codexWindowTest) matches(process string) bool {
	info, err := os.Stat(process)
	if err != nil || !info.IsDir() || !ownedByCurrentUser(info) {
		return false
	}
	cmdline, err := os.ReadFile(filepath.Join(process, "cmdline"))
	if err != nil || !isCodexTerminalClient(strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")) {
		return false
	}
	return attachedToTerminal(process) && linkIs(filepath.Join(process, "cwd"), window.directory) && window.connected(process)
}

// attachedToTerminal requires a terminal on stdin and the process in that
// terminal's foreground, not stopped.
func attachedToTerminal(process string) bool {
	stdin, err := os.Readlink(filepath.Join(process, "fd", "0"))
	if err != nil || !(strings.HasPrefix(stdin, "/dev/pts/") || strings.HasPrefix(stdin, "/dev/tty")) {
		return false
	}
	stat, err := os.ReadFile(filepath.Join(process, "stat"))
	return err == nil && foregroundOnTerminal(string(stat))
}

// linkIs reports whether a readable symlink points at want.
func linkIs(link, want string) bool {
	target, err := os.Readlink(link)
	return err == nil && target != "" && filepath.Clean(target) == want
}

// connected reports whether one of the process's sockets has the daemon's
// control socket as its peer.
func (window codexWindowTest) connected(process string) bool {
	descriptors, err := os.ReadDir(filepath.Join(process, "fd"))
	if err != nil {
		return false
	}
	for _, descriptor := range descriptors {
		inode, isSocket := socketInode(filepath.Join(process, "fd", descriptor.Name()))
		if isSocket && window.table[window.table[inode].Peer].Path == window.daemon && window.table[inode].Peer != 0 {
			return true
		}
	}
	return false
}

// socketInode reads the inode from a "socket:[N]" descriptor link.
func socketInode(link string) (uint32, bool) {
	target, err := os.Readlink(link)
	if err != nil || !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
		return 0, false
	}
	inode, err := strconv.ParseUint(target[len("socket:["):len(target)-1], 10, 32)
	return uint32(inode), err == nil
}
