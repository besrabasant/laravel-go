// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import "app/internal/relay/setupdoctor"

// oneInstallation (adapter) is a doctor inventory of a single app, so the
// doctor's checks can run on an app that setup just configured.
type oneInstallation setupdoctor.Installation

// Installations returns the one app.
func (installation oneInstallation) Installations() ([]setupdoctor.Installation, error) {
	return []setupdoctor.Installation{setupdoctor.Installation(installation)}, nil
}
