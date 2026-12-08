// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgescan

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// ProcScanner reads /proc (Linux).
type ProcScanner struct{ Root string }

// Bridges returns the relay:agent:proxy processes of installationID.
func (scanner ProcScanner) Bridges(installationID string) ([]Bridge, error) {
	entries, err := os.ReadDir(scanner.Root)
	if err != nil {
		return nil, err
	}
	var bridges []Bridge
	for _, entry := range entries {
		if pid, err := strconv.Atoi(entry.Name()); err == nil && scanner.isBridge(pid, installationID) {
			bridges = append(bridges, Bridge{PID: pid, Stale: scanner.stale(pid), Parent: scanner.parent(pid)})
		}
	}
	return bridges, nil
}

// isBridge reports whether pid runs relay:agent:proxy for the installation.
func (scanner ProcScanner) isBridge(pid int, installationID string) bool {
	data, err := os.ReadFile(filepath.Join(scanner.Root, strconv.Itoa(pid), "cmdline"))
	arguments := strings.Split(string(data), "\x00")
	return err == nil && contains(arguments, "relay:agent:proxy") && contains(arguments, "--installation-id="+installationID)
}

// stale reports whether the process's executable was replaced.
func (scanner ProcScanner) stale(pid int) bool {
	target, err := os.Readlink(filepath.Join(scanner.Root, strconv.Itoa(pid), "exe"))
	return err == nil && strings.HasSuffix(target, " (deleted)")
}

// LockHolder returns the PID holding a lock on lockPath, or 0.
func (scanner ProcScanner) LockHolder(lockPath string) (int, error) {
	key, err := fileKey(lockPath)
	if err != nil {
		return 0, nil
	}
	file, err := os.Open(filepath.Join(scanner.Root, "locks"))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return holderOf(bufio.NewScanner(file), key), nil
}

// lockKey identifies a file as /proc/locks does: device and inode.
type lockKey struct {
	major, minor uint32
	inode        uint64
}

// fileKey is the lock key of path.
func fileKey(path string) (lockKey, error) {
	var stat syscall.Stat_t
	if err := syscall.Stat(path, &stat); err != nil {
		return lockKey{}, err
	}
	return lockKey{major: unix.Major(stat.Dev), minor: unix.Minor(stat.Dev), inode: stat.Ino}, nil
}

// holderOf finds the owner PID of a granted lock on key; lines read
// "1: FLOCK ADVISORY WRITE 4242 08:02:1234 0 EOF" with hex device numbers.
func holderOf(lines *bufio.Scanner, key lockKey) int {
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) >= 6 && fields[1] != "->" && parseLockKey(fields[5]) == key {
			pid, _ := strconv.Atoi(fields[4])
			return pid
		}
	}
	return 0
}

// parseLockKey reads "major:minor:inode"; a malformed field gives a zero key.
func parseLockKey(field string) lockKey {
	parts := strings.Split(field, ":")
	if len(parts) != 3 {
		return lockKey{}
	}
	major, _ := strconv.ParseUint(parts[0], 16, 32)
	minor, _ := strconv.ParseUint(parts[1], 16, 32)
	inode, _ := strconv.ParseUint(parts[2], 10, 64)
	return lockKey{major: uint32(major), minor: uint32(minor), inode: inode}
}

// contains reports whether values holds value.
func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// parent reads the process's parent from its stat file, or 0.
func (scanner ProcScanner) parent(pid int) int {
	data, err := os.ReadFile(filepath.Join(scanner.Root, strconv.Itoa(pid), "stat"))
	end := strings.LastIndexByte(string(data), ')')
	if err != nil || end < 0 {
		return 0
	}
	fields := strings.Fields(string(data)[end+1:])
	if len(fields) < 2 {
		return 0
	}
	parent, _ := strconv.Atoi(fields[1])
	return parent
}
