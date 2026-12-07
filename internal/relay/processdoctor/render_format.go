// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteStopActions prints what --stop-orphans did, one line per process.
//
// Example: "PID 4242 agy: SIGTERM, SIGHUP, SIGKILL -> exited"
func WriteStopActions(output io.Writer, actions []StopAction) {
	if len(actions) == 0 {
		fmt.Fprintln(output, "No detached idle provider processes to stop.")
		return
	}
	for _, action := range actions {
		fmt.Fprintf(output, "PID %d %s: %s -> %s%s\n", action.Process.PID, action.Process.Identity.Label(),
			signalList(action.Sent), action.Result, errorSuffix(action.Err))
	}
}

// signalList joins the signals sent, or says none were.
func signalList(sent []StopSignal) string {
	if len(sent) == 0 {
		return "no signal sent"
	}
	names := make([]string, len(sent))
	for index, signal := range sent {
		names[index] = signal.String()
	}
	return strings.Join(names, ", ")
}

// errorSuffix appends a failure reason.
func errorSuffix(err error) string {
	if err == nil {
		return ""
	}
	return " (" + err.Error() + ")"
}

// formatAge prints a duration as days, hours, or minutes.
func formatAge(age time.Duration) string {
	switch {
	case age >= 24*time.Hour:
		return fmt.Sprintf("%dd%dh", int(age.Hours())/24, int(age.Hours())%24)
	case age >= time.Hour:
		return fmt.Sprintf("%dh%dm", int(age.Hours()), int(age.Minutes())%60)
	default:
		return fmt.Sprintf("%dm", int(age.Minutes()))
	}
}

// formatCPU prints CPU time in seconds.
func formatCPU(cpu time.Duration) string {
	return fmt.Sprintf("%.2fs", cpu.Seconds())
}

// yesNo prints a boolean column.
func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

// listOrDash prints a list, or "-" when empty.
func listOrDash(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	return strings.Join(values, ", ")
}
