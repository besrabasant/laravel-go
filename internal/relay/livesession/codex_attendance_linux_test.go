// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// daemonPath is the fake daemon's resolved control socket.
const daemonPath = "/tmp/codex-daemon-1000/abc"

// fakeSockets maps client inode 7 to daemon-side inode 8, and inode 9 to an
// unrelated server.
type fakeSockets struct{}

// UnixSockets returns the fixed table.
func (fakeSockets) UnixSockets() (map[uint32]unixSocket, error) {
	return map[uint32]unixSocket{7: {Peer: 8}, 8: {Path: daemonPath, Peer: 7}, 9: {Peer: 10}, 10: {Path: "/run/other.sock", Peer: 9}}, nil
}

// fakeWindow is one process in a fake /proc; empty links are left out.
type fakeWindow struct {
	stdin, cwd, stat string
	socket           uint32
	arguments        []string
}

// window is a Codex window that passes every check.
func window() fakeWindow {
	return fakeWindow{stdin: "/dev/pts/3", cwd: "/work", stat: "40 (codex) S 1 40 40 34816 40 0", socket: 7, arguments: []string{"codex", "resume"}}
}

// write creates the process directory under root.
func (process fakeWindow) write(t *testing.T, root string, pid int) {
	t.Helper()
	directory := filepath.Join(root, strconv.Itoa(pid))
	if err := os.MkdirAll(filepath.Join(directory, "fd"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFakeFile(t, filepath.Join(directory, "cmdline"), strings.Join(process.arguments, "\x00")+"\x00")
	writeFakeFile(t, filepath.Join(directory, "stat"), process.stat)
	fakeLink(t, process.stdin, filepath.Join(directory, "fd", "0"))
	fakeLink(t, process.cwd, filepath.Join(directory, "cwd"))
	fakeLink(t, "socket:["+strconv.FormatUint(uint64(process.socket), 10)+"]", filepath.Join(directory, "fd", "5"))
}

// writeFakeFile writes one file or fails the test.
func writeFakeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fakeLink creates one symlink unless target is empty.
func fakeLink(t *testing.T, target, link string) {
	t.Helper()
	if target == "" {
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// countWindows writes processes into a fake /proc and counts the windows
// in directory connected to the fake daemon.
func countWindows(t *testing.T, directory string, processes ...fakeWindow) int {
	t.Helper()
	root := t.TempDir()
	for index, process := range processes {
		process.write(t, root, 100+index)
	}
	count, _ := ProcCodexAttendance{root: root, sockets: fakeSockets{}}.Clients(daemonPath, directory)
	return count
}

// refusedWindows each change one property of a window so it must not count.
var refusedWindows = map[string]func(*fakeWindow){
	"headless":         func(p *fakeWindow) { p.arguments = []string{"codex", "exec", "hi"} },
	"no terminal":      func(p *fakeWindow) { p.stdin = "socket:[1]" },
	"other directory":  func(p *fakeWindow) { p.cwd = "/elsewhere" },
	"other daemon":     func(p *fakeWindow) { p.socket = 9 },
	"stopped":          func(p *fakeWindow) { p.stat = "40 (codex) T 1 40 40 34816 40 0" },
	"background group": func(p *fakeWindow) { p.stat = "40 (codex) S 1 40 40 34816 41 0" },
	"unreadable cwd":   func(p *fakeWindow) { p.cwd = "" },
	"unreadable stdin": func(p *fakeWindow) { p.stdin = "" },
}

// TestAttendanceCountsOnlyForegroundWindowsOnThisDaemon accepts a window
// and refuses one variation of it at a time.
func TestAttendanceCountsOnlyForegroundWindowsOnThisDaemon(t *testing.T) {
	if got := countWindows(t, "/work/", window()); got != 1 {
		t.Fatalf("window counted %d times", got)
	}
	for name, change := range refusedWindows {
		process := window()
		change(&process)
		if got := countWindows(t, "/work", process); got != 0 {
			t.Errorf("%s: counted %d", name, got)
		}
	}
}

// TestAttendanceCountsEveryWindowAndRefusesRelativeTargets reports two
// windows as two, and never matches an empty or relative directory.
func TestAttendanceCountsEveryWindowAndRefusesRelativeTargets(t *testing.T) {
	if got := countWindows(t, "/work", window(), window()); got != 2 {
		t.Fatalf("two windows counted %d", got)
	}
	attendance := ProcCodexAttendance{root: t.TempDir(), sockets: fakeSockets{}}
	for _, directory := range []string{"", "work", "."} {
		if _, err := attendance.Clients(daemonPath, directory); err == nil {
			t.Errorf("directory %q accepted", directory)
		}
	}
}
