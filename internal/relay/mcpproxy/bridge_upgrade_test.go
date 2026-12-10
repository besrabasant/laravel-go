// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"testing"

	"app/internal/relay/bridgeupgrade"
)

// errNoChild stands in for a child bridge that cannot start.
var errNoChild = errors.New("no child")

// TestFailedImageReplacementFallsBackToTheChild stops the workers and
// starts the child handover when the image cannot be replaced.
func TestFailedImageReplacementFallsBackToTheChild(t *testing.T) {
	upgrade, started := fakeBridgeUpgrade(errors.New("exec failed"))
	stopped := false
	if !upgrade.moveOnto(t.Context(), nil, func() { stopped = true }) {
		t.Fatal("a failed replacement was retried instead of falling back")
	}
	if !stopped || !*started {
		t.Fatalf("workers stopped %v, child started %v", stopped, *started)
	}
}

// TestBusySessionWaitsForTheNextCheck neither stops workers nor starts a
// child while the session has a request in flight.
func TestBusySessionWaitsForTheNextCheck(t *testing.T) {
	upgrade, started := fakeBridgeUpgrade(bridgeupgrade.ErrBusy)
	stopped := false
	if upgrade.moveOnto(t.Context(), nil, func() { stopped = true }) || stopped || *started {
		t.Fatal("a busy session was moved")
	}
}

// fakeBridgeUpgrade fails image replacement with replaceErr and records
// whether a child was started (it never starts).
func fakeBridgeUpgrade(replaceErr error) (bridgeUpgrade, *bool) {
	started := new(bool)
	return bridgeUpgrade{
		replaceImage: func(*bridgeupgrade.StdioTransport, func()) error { return replaceErr },
		starter: func() (bridgeupgrade.ChildStarter, error) {
			*started = true
			return nil, errNoChild
		},
	}, started
}

// TestAFailedReplacementTriesADetachedSuccessorFirst starts no child when
// the detached successor takes over (its Replace never returns then).
func TestAFailedReplacementTriesADetachedSuccessorFirst(t *testing.T) {
	upgrade, started := fakeBridgeUpgrade(errors.New("exec failed"))
	detached := false
	upgrade.detach = func(*bridgeupgrade.StdioTransport, func()) error {
		detached = true
		return errors.New("successor failed")
	}
	if !upgrade.moveOnto(t.Context(), nil, func() {}) || !detached || !*started {
		t.Fatalf("detached %v, child started %v; want both tried in order", detached, *started)
	}
}

// TestABusySessionIsNotDetached leaves a busy session for the next check.
func TestABusySessionIsNotDetached(t *testing.T) {
	upgrade, started := fakeBridgeUpgrade(bridgeupgrade.ErrBusy)
	upgrade.detach = func(*bridgeupgrade.StdioTransport, func()) error {
		t.Fatal("a busy session was detached")
		return nil
	}
	if upgrade.moveOnto(t.Context(), nil, func() {}) || *started {
		t.Fatal("a busy session was moved")
	}
}
