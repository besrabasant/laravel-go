// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"app/internal/relay/processdoctor"
)

// deletedSuffix is what the kernel appends to a descriptor target whose
// file was removed, as for a pseudo-terminal whose window closed.
const deletedSuffix = " (deleted)"

// terminalState classifies a process's stdio. Only descriptor targets are
// read, never data.
func terminalState(root string, pid int, controllingTerminal int) processdoctor.TerminalState {
	gone, onTerminal := stdioTerminals(root, pid)
	switch {
	case gone, onTerminal && controllingTerminal == 0:
		return processdoctor.TerminalGone
	case onTerminal || controllingTerminal != 0:
		return processdoctor.TerminalAttached
	default:
		return processdoctor.TerminalNone
	}
}

// stdioTerminals reports whether descriptors 0-2 point at a deleted
// terminal, and whether any points at a terminal at all.
func stdioTerminals(root string, pid int) (gone, onTerminal bool) {
	for descriptor := range 3 {
		target, err := os.Readlink(filepath.Join(root, strconv.Itoa(pid), "fd", strconv.Itoa(descriptor)))
		if err != nil || !terminalDevice(target) {
			continue
		}
		onTerminal = true
		gone = gone || strings.HasSuffix(target, deletedSuffix)
	}
	return gone, onTerminal
}

// terminalDevice matches pseudo-terminals and virtual consoles.
func terminalDevice(target string) bool {
	return strings.HasPrefix(target, "/dev/pts/") || strings.HasPrefix(target, "/dev/tty")
}
