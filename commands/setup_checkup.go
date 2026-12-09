// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"

	"app/internal/relay/setupdoctor"
	"app/internal/relay/setupwizard"
)

// doctorCheckup (adapter) runs the checks of `agent-relay doctor` on one
// app set up by the wizard, without fixing anything.
type doctorCheckup struct{}

// Check reports each failed check with its fix.
func (doctorCheckup) Check(ctx context.Context, installed setupwizard.Installed) setupwizard.Health {
	installation := oneInstallation{Client: string(installed.Client.Kind), ID: installed.InstallationID}
	reports, err := setupdoctor.New(installation, doctorChecks()...).Run(ctx, false)
	if err != nil {
		return setupwizard.Health{Problems: []string{"The checks could not run: " + err.Error()}}
	}
	return setupwizard.Health{Problems: problemsOf(reports)}
}

// problemsOf lists the failed findings, marking those doctor --fix repairs.
func problemsOf(reports []setupdoctor.Report) []string {
	var problems []string
	for _, report := range reports {
		for _, finding := range report.Findings {
			if finding.Status == setupdoctor.Passed {
				continue
			}
			problem := finding.Check + ": " + finding.Detail
			if finding.Fix != nil {
				problem += " Run agent-relay doctor --fix to repair it."
			}
			problems = append(problems, problem)
		}
	}
	return problems
}
