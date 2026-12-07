// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"os"
	"strconv"
	"strings"
)

// systemProcessLiveness reads /proc to confirm a registry entry's owner.
type systemProcessLiveness struct{}

// Running reports whether pid is alive and started at startTime, given as
// the clock-tick start time from field 22 of /proc/<pid>/stat (the value
// Claude Code records as procStart). Zombies do not count.
func (systemProcessLiveness) Running(pid int, startTime string) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	end := strings.LastIndexByte(string(stat), ')')
	if end < 0 {
		return false
	}
	fields := strings.Fields(string(stat[end+1:]))
	return len(fields) > 19 && fields[0] != "Z" && fields[19] == startTime
}
