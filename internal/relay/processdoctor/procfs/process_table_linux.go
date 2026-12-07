// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"app/internal/relay/processdoctor"
)

// LinuxProcessTable implements processdoctor.ProcessTable and
// processdoctor.ProcessIdentity over a /proc tree.
type LinuxProcessTable struct {
	root     string                           // Usually "/proc".
	uid      uint32                           // Only this user's processes are listed.
	excluded map[processdoctor.ProcessID]bool // The doctor itself and its ancestors.
	bootTime time.Time                        // Converts start ticks to wall time.
}

// NewLinuxProcessTable reads the boot time and excludes the calling process
// and its ancestors, so the doctor never reports or stops its own shell.
func NewLinuxProcessTable(root string) (LinuxProcessTable, error) {
	boot, err := readBootTime(root)
	if err != nil {
		return LinuxProcessTable{}, err
	}
	excluded := ancestorsOf(root, os.Getpid())
	return LinuxProcessTable{root: root, uid: uint32(os.Getuid()), excluded: excluded, bootTime: boot}, nil
}

// ProviderProcesses lists the user's provider CLIs and relay bridges.
// Processes that exit during the scan are skipped.
func (table LinuxProcessTable) ProviderProcesses() ([]processdoctor.ProcessSnapshot, error) {
	entries, err := os.ReadDir(table.root)
	if err != nil {
		return nil, err
	}
	var snapshots []processdoctor.ProcessSnapshot
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || table.excluded[processdoctor.ProcessID(pid)] {
			continue
		}
		if snapshot, ok := table.snapshot(pid); ok {
			snapshots = append(snapshots, snapshot)
		}
	}
	return snapshots, nil
}

// snapshot describes one process if it is the user's and is watched.
func (table LinuxProcessTable) snapshot(pid int) (processdoctor.ProcessSnapshot, bool) {
	if !table.ownedByUser(pid) {
		return processdoctor.ProcessSnapshot{}, false
	}
	identity, watched := processdoctor.IdentifyCommand(readCommandLine(table.root, pid))
	stat, err := readProcStat(table.root, pid)
	if !watched || err != nil || stat.state == "Z" {
		return processdoctor.ProcessSnapshot{}, false
	}
	return processdoctor.ProcessSnapshot{
		PID: processdoctor.ProcessID(pid), Identity: identity,
		Parent: table.parentKind(stat.parentPID), ParentPID: processdoctor.ProcessID(stat.parentPID),
		Terminal:  terminalState(table.root, pid, stat.terminal),
		StartedAt: table.startedAt(stat), CPUTime: ticksToDuration(stat.cpuTicks),
	}, true
}

// Running reports whether pid is alive, not a zombie, and started at
// startedAt. A missing process is not an error.
func (table LinuxProcessTable) Running(pid processdoctor.ProcessID, startedAt time.Time) (bool, error) {
	stat, err := readProcStat(table.root, int(pid))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return stat.state != "Z" && table.startedAt(stat).Equal(startedAt), nil
}

// ownedByUser checks the real owner of /proc/<pid>.
func (table LinuxProcessTable) ownedByUser(pid int) bool {
	info, err := os.Stat(filepath.Join(table.root, strconv.Itoa(pid)))
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == table.uid
}

// parentKind recognises adoption by init or by the user's systemd manager.
func (table LinuxProcessTable) parentKind(parent int) processdoctor.ParentKind {
	if parent == 1 {
		return processdoctor.ParentInit
	}
	argv := readCommandLine(table.root, parent)
	if len(argv) > 0 && filepath.Base(argv[0]) == "systemd" && slices.Contains(argv, "--user") {
		return processdoctor.ParentUserManager
	}
	return processdoctor.ParentProcess
}

// startedAt converts a process's start ticks to wall-clock time.
func (table LinuxProcessTable) startedAt(stat procStat) time.Time {
	return table.bootTime.Add(ticksToDuration(stat.startTicks))
}

// ancestorsOf returns pid and every ancestor up to init.
func ancestorsOf(root string, pid int) map[processdoctor.ProcessID]bool {
	ancestors := map[processdoctor.ProcessID]bool{}
	for pid > 0 && !ancestors[processdoctor.ProcessID(pid)] {
		ancestors[processdoctor.ProcessID(pid)] = true
		stat, err := readProcStat(root, pid)
		if err != nil {
			break
		}
		pid = stat.parentPID
	}
	return ancestors
}
