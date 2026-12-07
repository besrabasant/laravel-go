// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package procfs

import "app/internal/relay/processdoctor"

// NewSystemDoctorPorts reports that this system has no /proc adapter.
func NewSystemDoctorPorts() (processdoctor.DoctorPorts, error) {
	return processdoctor.DoctorPorts{}, ErrUnsupported
}
