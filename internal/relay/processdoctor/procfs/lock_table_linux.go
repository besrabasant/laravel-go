// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"app/internal/relay/processdoctor"
)

// fileKey identifies a file the way /proc/locks does.
type fileKey struct {
	major, minor uint32
	inode        uint64
}

// LinuxLockTable implements processdoctor.LockTable from /proc/locks. It
// only stats lock files; it never opens, locks, creates, or deletes them.
type LinuxLockTable struct {
	locksPath   string // Usually "/proc/locks".
	presenceDir string // Antigravity presence locks.
	watcherDir  string // Agent Relay watcher locks.
}

// NewLinuxLockTable reads holders from locksPath for the two lock
// directories.
func NewLinuxLockTable(locksPath, presenceDir, watcherDir string) LinuxLockTable {
	return LinuxLockTable{locksPath: locksPath, presenceDir: presenceDir, watcherDir: watcherDir}
}

// Locks returns held presence locks and every watcher lock. Watcher lock
// names are the hashed installation IDs, never the raw IDs.
func (table LinuxLockTable) Locks() ([]processdoctor.HeldLock, error) {
	holders, err := readLockHolders(table.locksPath)
	if err != nil {
		return nil, err
	}
	var locks []processdoctor.HeldLock
	for name, key := range lockFiles(table.presenceDir) {
		if holders[key] > 0 {
			locks = append(locks, processdoctor.HeldLock{Kind: processdoctor.LockAntigravityPresence, Name: name, Holder: holders[key]})
		}
	}
	for name, key := range lockFiles(table.watcherDir) {
		hash := string(processdoctor.HashInstallationID(name))
		locks = append(locks, processdoctor.HeldLock{Kind: processdoctor.LockRelayWatcher, Name: hash, Holder: holders[key]})
	}
	return locks, nil
}

// lockFiles maps "<name>.lock" files in directory to their file keys. A
// missing directory has no locks.
func lockFiles(directory string) map[string]fileKey {
	files := map[string]fileKey{}
	entries, _ := os.ReadDir(directory)
	for _, entry := range entries {
		name, isLock := strings.CutSuffix(entry.Name(), ".lock")
		info, err := os.Stat(filepath.Join(directory, entry.Name()))
		if !isLock || err != nil || !info.Mode().IsRegular() {
			continue
		}
		stat := info.Sys().(*syscall.Stat_t)
		files[name] = fileKey{major: unix.Major(stat.Dev), minor: unix.Minor(stat.Dev), inode: stat.Ino}
	}
	return files
}

// readLockHolders maps locked files to their holding PIDs. Waiting
// requests ("->") and locks without an owner PID are skipped.
func readLockHolders(path string) (map[fileKey]processdoctor.ProcessID, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	holders := map[fileKey]processdoctor.ProcessID{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if key, pid, ok := parseLockLine(scanner.Text()); ok {
			holders[key] = pid
		}
	}
	return holders, scanner.Err()
}

// parseLockLine reads "1: FLOCK  ADVISORY  WRITE 4242 08:02:1234 0 EOF",
// where the device numbers are hexadecimal and the inode decimal.
func parseLockLine(line string) (fileKey, processdoctor.ProcessID, bool) {
	fields := strings.Fields(line)
	if len(fields) < 6 || fields[1] == "->" {
		return fileKey{}, 0, false
	}
	pid, err := strconv.Atoi(fields[4])
	key, keyOK := parseFileKey(fields[5])
	if err != nil || pid <= 0 || !keyOK {
		return fileKey{}, 0, false
	}
	return key, processdoctor.ProcessID(pid), true
}

// parseFileKey reads "major:minor:inode" with hexadecimal device numbers.
func parseFileKey(field string) (fileKey, bool) {
	parts := strings.Split(field, ":")
	if len(parts) != 3 {
		return fileKey{}, false
	}
	major, errMajor := strconv.ParseUint(parts[0], 16, 32)
	minor, errMinor := strconv.ParseUint(parts[1], 16, 32)
	inode, errInode := strconv.ParseUint(parts[2], 10, 64)
	ok := errMajor == nil && errMinor == nil && errInode == nil
	return fileKey{major: uint32(major), minor: uint32(minor), inode: inode}, ok
}
