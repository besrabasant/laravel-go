// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package setupdoctor is the core of `agent-relay doctor`: it runs the
// setup checks for every enrolled agent app and, when asked, applies the
// fixes the checks offer. Checks and the inventory are adapters behind
// the ports below, so the rules are tested with fakes.
package setupdoctor

import "context"

// Status is the outcome of one check.
type Status int

const (
	// Passed means the check found nothing wrong.
	Passed Status = iota
	// Failed means the app cannot use the relay until this is fixed.
	Failed
)

// Installation is one agent app enrolled on this machine.
type Installation struct {
	Client string
	ID     string
}

// Finding is what one check found for one installation.
type Finding struct {
	Check  string
	Status Status
	// Detail says what was found, and for a failure what to do.
	Detail string
	// Fix repairs the failure; nil when only the person can.
	Fix func(ctx context.Context) error
	// Blocks skips the installation's later checks after a failure.
	Blocks bool
}

// Check (port) inspects one installation.
type Check interface {
	Run(ctx context.Context, installation Installation) Finding
}

// Inventory (port) lists the enrolled installations.
type Inventory interface {
	Installations() ([]Installation, error)
}

// Report is the findings of one installation, after any fixes.
type Report struct {
	Installation Installation
	Findings     []Finding
	// Fixed names the checks repaired by this run.
	Fixed []string
}

// Doctor runs checks in order for each installation. Build it with [New].
type Doctor struct {
	inventory Inventory
	checks    []Check
}

// New is a doctor over the inventory and ordered checks.
func New(inventory Inventory, checks ...Check) *Doctor {
	return &Doctor{inventory: inventory, checks: checks}
}

// Run checks every installation; with fix it repairs what it can.
func (doctor *Doctor) Run(ctx context.Context, fix bool) ([]Report, error) {
	installations, err := doctor.inventory.Installations()
	if err != nil {
		return nil, err
	}
	reports := make([]Report, 0, len(installations))
	for _, installation := range installations {
		reports = append(reports, doctor.examine(ctx, installation, fix))
	}
	return reports, nil
}

// examine runs the checks for one installation until one blocks.
func (doctor *Doctor) examine(ctx context.Context, installation Installation, fix bool) Report {
	report := Report{Installation: installation}
	for _, check := range doctor.checks {
		finding := check.Run(ctx, installation)
		if fix && finding.Status == Failed && finding.Fix != nil {
			finding = repaired(ctx, check, installation, finding, &report)
		}
		report.Findings = append(report.Findings, finding)
		if finding.Status == Failed && finding.Blocks {
			break
		}
	}
	return report
}

// repaired applies the fix and checks again.
func repaired(ctx context.Context, check Check, installation Installation, finding Finding, report *Report) Finding {
	if err := finding.Fix(ctx); err != nil {
		finding.Detail += " (fix failed: " + err.Error() + ")"
		finding.Fix = nil
		return finding
	}
	again := check.Run(ctx, installation)
	if again.Status == Passed {
		report.Fixed = append(report.Fixed, again.Check)
	}
	return again
}

// Healthy reports whether every finding passed.
func Healthy(reports []Report) bool {
	for _, report := range reports {
		for _, finding := range report.Findings {
			if finding.Status != Passed {
				return false
			}
		}
	}
	return true
}
