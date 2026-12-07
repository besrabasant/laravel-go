// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Launch reads the Claude process's command line from /proc. Settings files
// (permissions.defaultMode) and a mode switched inside the session are not
// visible here; only the launch flags are.
func (ProcClaudeLaunchCheck) Launch(pid int) (ClaudeLaunch, error) {
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return ClaudeLaunch{}, fmt.Errorf("read the Claude process command line: %w", err)
	}
	return parseClaudeLaunch(strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")), nil
}
