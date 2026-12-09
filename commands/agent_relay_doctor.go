// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"slices"

	"go.laravel.com/console"

	"app/internal/relay/setupdoctor"
)

// errDoctorFoundProblems ends a run that left something broken.
var errDoctorFoundProblems = errors.New("agent-relay doctor found problems; see above")

// AgentRelayDoctor is `agent-relay doctor`: it checks that each enrolled
// agent app can use the relay and, with --fix, repairs what it can.
type AgentRelayDoctor struct {
	fix bool
}

// Name is the command name.
func (*AgentRelayDoctor) Name() string { return "doctor" }

// Description is shown in the command list.
func (*AgentRelayDoctor) Description() string {
	return "Check that each connected agent app can use Agent Relay (--fix repairs what it can)"
}

// Flags binds --fix.
func (command *AgentRelayDoctor) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&command.fix, "fix", false, "Repair the problems that have a fix")
}

// Run checks every enrolled app and prints the findings.
func (command *AgentRelayDoctor) Run(ctx context.Context, c *console.Console) error {
	doctor := setupdoctor.New(enrolledInventory{}, doctorChecks()...)
	reports, err := doctor.Run(ctx, command.fix)
	if err != nil {
		return err
	}
	if len(reports) == 0 {
		c.Warn("No agent app is connected on this machine. Run agent-relay setup.")
		return nil
	}
	printDoctorReports(c, reports, command.fix)
	if !setupdoctor.Healthy(reports) {
		return errDoctorFoundProblems
	}
	return nil
}

// doctorChecks are the checks of each app, in the order they run.
func doctorChecks() []setupdoctor.Check {
	return []setupdoctor.Check{entryCheck{}, bridgeCheck{}, tokenCheck{}, relayCheck{}, acceptedCheck{}, localStateCheck{}, inviteKeyCheck{}, claudeHookCheck{}}
}

// printDoctorReports prints each app's findings and what to do next.
func printDoctorReports(c *console.Console, reports []setupdoctor.Report, fixed bool) {
	for _, report := range reports {
		c.Info(clientLabel(report.Installation.Client))
		for _, finding := range report.Findings {
			printFinding(c, finding, report.Fixed)
		}
	}
	if !fixed && fixable(reports) {
		c.Line("Run agent-relay doctor --fix to repair the problems marked (fixable).")
	}
	c.Line("Leftover agent processes are checked separately by agent-relay relay:agent:doctor.")
}

// printFinding prints one finding.
func printFinding(c *console.Console, finding setupdoctor.Finding, fixed []string) {
	switch {
	case finding.Status == setupdoctor.Passed && slices.Contains(fixed, finding.Check):
		c.Successf("  %s: fixed. %s", finding.Check, finding.Detail)
	case finding.Status == setupdoctor.Passed:
		c.Linef("  %s: ok. %s", finding.Check, finding.Detail)
	case finding.Fix != nil:
		c.Warn("  " + finding.Check + ": " + finding.Detail + " (fixable)")
	default:
		c.Warn("  " + finding.Check + ": " + finding.Detail)
	}
}

// fixable reports whether any failure has a fix.
func fixable(reports []setupdoctor.Report) bool {
	for _, report := range reports {
		for _, finding := range report.Findings {
			if finding.Status == setupdoctor.Failed && finding.Fix != nil {
				return true
			}
		}
	}
	return false
}
