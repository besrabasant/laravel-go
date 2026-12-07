// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"errors"
	"time"

	"golang.org/x/sys/unix"

	"app/internal/relay/processdoctor"
)

// stopSignals maps the doctor's escalation steps to Unix signals.
var stopSignals = map[processdoctor.StopSignal]unix.Signal{
	processdoctor.StopTerminate: unix.SIGTERM,
	processdoctor.StopHangup:    unix.SIGHUP,
	processdoctor.StopKill:      unix.SIGKILL,
}

// PidfdSignaller implements processdoctor.Signaller with a pidfd, so the
// signal reaches the process that was verified and never a process that
// later reused its PID. It needs Linux 5.3 or newer.
type PidfdSignaller struct {
	identity processdoctor.ProcessIdentity
}

// NewPidfdSignaller verifies process identity through identity.
func NewPidfdSignaller(identity processdoctor.ProcessIdentity) PidfdSignaller {
	return PidfdSignaller{identity: identity}
}

// Signal pins the PID with a pidfd, then checks it is still the process
// that started at startedAt, then signals through the pidfd.
func (signaller PidfdSignaller) Signal(pid processdoctor.ProcessID, startedAt time.Time, signal processdoctor.StopSignal) error {
	descriptor, err := signaller.pinVerified(pid, startedAt)
	if err != nil {
		return err
	}
	defer unix.Close(descriptor)
	return goneOnESRCH(unix.PidfdSendSignal(descriptor, stopSignals[signal], nil, 0))
}

// pinVerified opens a pidfd and only then checks the start time, so the
// descriptor cannot refer to a process that reused the PID after the check.
func (signaller PidfdSignaller) pinVerified(pid processdoctor.ProcessID, startedAt time.Time) (int, error) {
	descriptor, err := unix.PidfdOpen(int(pid), 0)
	if err != nil {
		return -1, goneOnESRCH(err)
	}
	running, err := signaller.identity.Running(pid, startedAt)
	if err == nil && !running {
		err = processdoctor.ErrProcessGone
	}
	if err != nil {
		unix.Close(descriptor)
		return -1, err
	}
	return descriptor, nil
}

// goneOnESRCH maps "no such process" to processdoctor.ErrProcessGone.
func goneOnESRCH(err error) error {
	if errors.Is(err, unix.ESRCH) {
		return processdoctor.ErrProcessGone
	}
	return err
}
