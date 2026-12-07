// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"strconv"
	"strings"
)

// foregroundOnTerminal reports, from the text of /proc/<pid>/stat, whether
// the process is not stopped and its process group is the foreground group
// of its controlling terminal. The command name may hold spaces and
// parentheses, so fields are read after the last ')'.
//
// Example: "4242 (codex) S 1 4242 4242 34817 4242 ..." is in the foreground.
func foregroundOnTerminal(stat string) bool {
	end := strings.LastIndexByte(stat, ')')
	if end < 0 {
		return false
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 6 || fields[0] == "T" || fields[0] == "t" {
		return false
	}
	group, groupErr := strconv.Atoi(fields[2])
	foreground, foregroundErr := strconv.Atoi(fields[5])
	return groupErr == nil && foregroundErr == nil && foreground > 0 && foreground == group
}
