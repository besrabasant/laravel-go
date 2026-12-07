// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
)

// DevelopmentChannelsEnabled reads the Claude process's command line from
// /proc and reports whether it was started with the development-channels
// flag. Without it Claude Code ignores channel notifications, so a push
// would never be seen.
func (ProcClaudeLaunchCheck) DevelopmentChannelsEnabled(pid int) (bool, error) {
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return false, fmt.Errorf("read the Claude process command line: %w", err)
	}
	for _, argument := range bytes.Split(cmdline, []byte{0}) {
		if bytes.Equal(argument, []byte(developmentChannelsFlag)) || bytes.HasPrefix(argument, []byte(developmentChannelsFlag+"=")) {
			return true, nil
		}
	}
	return false, nil
}
