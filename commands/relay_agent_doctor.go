// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"runtime"

	"go.laravel.com/console"

	"app/internal/relay/processdoctor"
	"app/internal/relay/processdoctor/procfs"
)

// RelayAgentDoctor reports provider CLI processes and Agent Relay bridges
// that outlived their terminal or parent, and the watcher and Antigravity
// presence locks they hold. It is read-only unless --stop-orphans is given.
//
// Example:
//
//	agent-relay relay:agent:doctor
//	agent-relay relay:agent:doctor --stop-orphans
type RelayAgentDoctor struct {
	stopOrphans bool // Stop detached, idle processes after reporting.
}

// Name identifies this command in the Laravel for Go command registry.
func (*RelayAgentDoctor) Name() string { return "relay:agent:doctor" }

// Description explains the diagnosis.
func (*RelayAgentDoctor) Description() string {
	return "Report provider CLI processes that lost their terminal and the locks they hold"
}

// Flags declares the explicit opt-in for stopping processes.
func (command *RelayAgentDoctor) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&command.stopOrphans, "stop-orphans", false,
		"Stop processes whose terminal is gone and that are idle: SIGTERM, then SIGHUP, then SIGKILL")
}

// Run prints the report and, only with --stop-orphans, stops the
// stoppable processes and prints what it did.
func (command *RelayAgentDoctor) Run(_ context.Context, c *console.Console) error {
	ports, err := procfs.NewSystemDoctorPorts()
	if errors.Is(err, procfs.ErrUnsupported) {
		c.Warnf("relay:agent:doctor is not supported on %s.", runtime.GOOS)
		return nil
	}
	if err != nil {
		return err
	}
	return command.diagnose(c, processdoctor.NewProcessDoctor(ports))
}

// diagnose prints the report and applies --stop-orphans.
func (command *RelayAgentDoctor) diagnose(c *console.Console, doctor processdoctor.ProcessDoctor) error {
	report, err := doctor.Diagnose()
	if err != nil {
		return err
	}
	processdoctor.WriteReport(c.Stdout(), report)
	command.stopIfRequested(c, doctor, report)
	return nil
}

// stopIfRequested runs the stop escalation only when the flag was given.
func (command *RelayAgentDoctor) stopIfRequested(c *console.Console, doctor processdoctor.ProcessDoctor, report processdoctor.Report) {
	if !command.stopOrphans {
		c.Line("Report only. Pass --stop-orphans to stop processes marked STOPPABLE.")
		return
	}
	processdoctor.WriteStopActions(c.Stdout(), doctor.StopOrphans(report))
}
