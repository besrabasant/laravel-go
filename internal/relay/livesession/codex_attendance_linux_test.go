// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeProcess writes one process into a fake /proc: its command line, a
// stdin link, and a working-directory link.
func fakeProcess(t *testing.T, root, pid, stdin, cwd string, arguments ...string) {
	t.Helper()
	process := filepath.Join(root, pid)
	if err := os.MkdirAll(filepath.Join(process, "fd"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmdline := []byte(strings.Join(arguments, "\x00") + "\x00")
	if err := os.WriteFile(filepath.Join(process, "cmdline"), cmdline, 0o600); err != nil {
		t.Fatal(err)
	}
	fakeLink(t, stdin, filepath.Join(process, "fd", "0"))
	fakeLink(t, cwd, filepath.Join(process, "cwd"))
}

// fakeLink creates one symlink or fails the test.
func fakeLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// TestAttendanceNeedsATerminalClientInTheDirectory ignores the daemon,
// exec runs, MCP servers, clients without a terminal, and other directories.
func TestAttendanceNeedsATerminalClientInTheDirectory(t *testing.T) {
	root := t.TempDir()
	fakeProcess(t, root, "10", "/dev/null", "/work", "/opt/codex", "app-server", "--listen", "unix://")
	fakeProcess(t, root, "11", "/dev/pts/3", "/work", "codex", "exec", "hi")
	fakeProcess(t, root, "12", "socket:[1]", "/work", "codex", "resume")
	fakeProcess(t, root, "13", "/dev/pts/4", "/elsewhere", "codex", "resume")
	attendance := ProcCodexAttendance{root: root}
	if attended, err := attendance.Attended("/work"); err != nil || attended {
		t.Fatalf("no window counted as attended: %v, %v", attended, err)
	}
	fakeProcess(t, root, "14", "/dev/pts/5", "/work", "/usr/bin/node", "/usr/lib/node_modules/.bin/codex", "resume")
	if attended, err := attendance.Attended("/work/"); err != nil || !attended {
		t.Fatalf("open window not found: %v, %v", attended, err)
	}
}
