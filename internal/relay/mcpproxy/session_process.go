// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// sessionProcessEnvironment carries the agent process's ID to a bridge on
// a newly installed binary. After a child handover its own parent is the
// older bridge rather than the agent; after an image replacement it keeps
// the old image's parent, and the variable names the same process.
const sessionProcessEnvironment = "AGENT_RELAY_SESSION_PID"

// maxUpgradeChain bounds how many bridges may sit between the agent and
// this process.
const maxUpgradeChain = 8

// sessionProcess returns the ID of the agent process (Claude Code, Codex,
// agy) this bridge serves: the parent, or after an upgrade the ancestor
// named by the environment, which is used only when it really is one.
func sessionProcess() int {
	named, err := strconv.Atoi(os.Getenv(sessionProcessEnvironment))
	if err == nil && named > 0 && isAncestor(named) {
		return named
	}
	return os.Getppid()
}

// isAncestor reports whether pid is above this process within the bound.
func isAncestor(pid int) bool {
	current := os.Getppid()
	for range maxUpgradeChain {
		if current == pid {
			return true
		}
		parent, err := parentOf(current)
		if err != nil || parent <= 1 {
			return false
		}
		current = parent
	}
	return false
}

// parentOf reads a process's parent from /proc/<pid>/stat.
func parentOf(pid int) (int, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	end := strings.LastIndexByte(string(data), ')')
	fields := strings.Fields(string(data)[end+1:])
	if end < 0 || len(fields) < 2 {
		return 0, fmt.Errorf("unexpected /proc/%d/stat", pid)
	}
	return strconv.Atoi(fields[1])
}
