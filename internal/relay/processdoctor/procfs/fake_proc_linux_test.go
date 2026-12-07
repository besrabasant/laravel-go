// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/internal/relay/processdoctor"
)

// fakeBootTime is the btime written to every fake /proc/stat.
var fakeBootTime = time.Unix(1_000_000, 0)

// fakeProcess describes one entry of a fake /proc tree.
type fakeProcess struct {
	pid, parent, terminal int
	state                 string
	argv                  string    // Space-separated command line.
	stdio                 [3]string // Descriptor 0-2 link targets.
	startTicks, cpuTicks  int
}

// newFakeProcRoot creates a /proc tree with /proc/stat and the processes.
func newFakeProcRoot(t *testing.T, processes ...fakeProcess) string {
	t.Helper()
	root := t.TempDir()
	writeFakeFile(t, filepath.Join(root, "stat"), fmt.Sprintf("cpu 1 2 3\nbtime %d\n", fakeBootTime.Unix()))
	for _, process := range processes {
		addFakeProcess(t, root, process)
	}
	return root
}

// addFakeProcess writes stat, cmdline, and descriptor links for one process.
func addFakeProcess(t *testing.T, root string, process fakeProcess) {
	t.Helper()
	directory := filepath.Join(root, strconv.Itoa(process.pid))
	if err := os.MkdirAll(filepath.Join(directory, "fd"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFakeFile(t, filepath.Join(directory, "stat"), fakeStatLine(process))
	writeFakeFile(t, filepath.Join(directory, "cmdline"), strings.ReplaceAll(process.argv, " ", "\x00")+"\x00")
	for descriptor, target := range process.stdio {
		if err := os.Symlink(target, filepath.Join(directory, "fd", strconv.Itoa(descriptor))); err != nil {
			t.Fatal(err)
		}
	}
}

// fakeStatLine renders /proc/<pid>/stat with a command name containing a
// space and a parenthesis, as real names may.
func fakeStatLine(process fakeProcess) string {
	return fmt.Sprintf("%d (odd) name) %s %d 0 0 %d 0 0 0 0 0 0 %d 0 0 0 20 0 1 0 %d 0 0\n",
		process.pid, process.state, process.parent, process.terminal, process.cpuTicks, process.startTicks)
}

// writeFakeFile writes one fake /proc file.
func writeFakeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

// newFakeProcessTable reads root as the current user, excluding nothing.
func newFakeProcessTable(t *testing.T, root string) LinuxProcessTable {
	t.Helper()
	boot, err := readBootTime(root)
	if err != nil {
		t.Fatal(err)
	}
	return LinuxProcessTable{root: root, uid: uint32(os.Getuid()), excluded: map[processdoctor.ProcessID]bool{}, bootTime: boot}
}
