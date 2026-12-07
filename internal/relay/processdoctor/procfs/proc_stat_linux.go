// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// clockTicksPerSecond is Linux's USER_HZ, the unit of /proc/<pid>/stat
// times. It is 100 on every architecture Go supports.
const clockTicksPerSecond = 100

// errMalformedStat rejects a stat file that does not parse.
var errMalformedStat = errors.New("malformed /proc stat")

// procStat holds the /proc/<pid>/stat fields the doctor uses.
type procStat struct {
	state      string // Single-letter scheduler state; "Z" is a zombie.
	parentPID  int
	terminal   int    // tty_nr; 0 when there is no controlling terminal.
	cpuTicks   uint64 // utime + stime.
	startTicks uint64 // Start time after boot; with the PID, an identity.
}

// readProcStat parses /proc/<pid>/stat. The command name in parentheses
// may contain spaces, so fields are read after its last ')'.
func readProcStat(root string, pid int) (procStat, error) {
	data, err := os.ReadFile(filepath.Join(root, strconv.Itoa(pid), "stat"))
	if err != nil {
		return procStat{}, err
	}
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return procStat{}, errMalformedStat
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 20 {
		return procStat{}, errMalformedStat
	}
	return statFromFields(fields), nil
}

// statFromFields converts the fields after the command name (field 3 on).
func statFromFields(fields []string) procStat {
	number := func(index int) uint64 {
		value, _ := strconv.ParseUint(fields[index], 10, 64)
		return value
	}
	parent, _ := strconv.Atoi(fields[1])
	terminal, _ := strconv.Atoi(fields[4])
	return procStat{
		state: fields[0], parentPID: parent, terminal: terminal,
		cpuTicks: number(11) + number(12), startTicks: number(19),
	}
}

// ticksToDuration converts clock ticks.
func ticksToDuration(ticks uint64) time.Duration {
	return time.Duration(ticks) * time.Second / clockTicksPerSecond
}

// readBootTime reads the boot time ("btime") from /proc/stat.
func readBootTime(root string) (time.Time, error) {
	file, err := os.Open(filepath.Join(root, "stat"))
	if err != nil {
		return time.Time{}, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if value, found := strings.CutPrefix(scanner.Text(), "btime "); found {
			seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			return time.Unix(seconds, 0), err
		}
	}
	return time.Time{}, errMalformedStat
}

// readCommandLine splits /proc/<pid>/cmdline into arguments.
func readCommandLine(root string, pid int) []string {
	data, err := os.ReadFile(filepath.Join(root, strconv.Itoa(pid), "cmdline"))
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
}
