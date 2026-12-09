// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupdoctor

import (
	"context"
	"slices"
	"testing"
)

// fakeInventory lists one Codex installation.
type fakeInventory struct{}

// Installations returns the one installation.
func (fakeInventory) Installations() ([]Installation, error) {
	return []Installation{{Client: "codex", ID: "id"}}, nil
}

// fakeCheck fails until fixed, when it has a fix.
type fakeCheck struct {
	name    string
	broken  bool
	fixable bool
	blocks  bool
	ran     int
}

// Run reports the check's current state.
func (check *fakeCheck) Run(context.Context, Installation) Finding {
	check.ran++
	if !check.broken {
		return Finding{Check: check.name, Status: Passed}
	}
	finding := Finding{Check: check.name, Status: Failed, Blocks: check.blocks}
	if check.fixable {
		finding.Fix = func(context.Context) error { check.broken = false; return nil }
	}
	return finding
}

// TestFixRepairsAndChecksAgain applies only with fix, and re-checks.
func TestFixRepairsAndChecksAgain(t *testing.T) {
	check := &fakeCheck{name: "bridge", broken: true, fixable: true}
	doctor := New(fakeInventory{}, check)
	reports, _ := doctor.Run(context.Background(), false)
	if Healthy(reports) || !check.broken {
		t.Fatalf("report-only run changed something: %+v", reports)
	}
	reports, _ = doctor.Run(context.Background(), true)
	if !Healthy(reports) || !slices.Equal(reports[0].Fixed, []string{"bridge"}) {
		t.Fatalf("fix run: %+v", reports)
	}
}

// TestABlockingFailureSkipsLaterChecks stops after an unfixable blocker.
func TestABlockingFailureSkipsLaterChecks(t *testing.T) {
	entry := &fakeCheck{name: "entry", broken: true, blocks: true}
	token := &fakeCheck{name: "token"}
	reports, _ := New(fakeInventory{}, entry, token).Run(context.Background(), true)
	if token.ran != 0 || len(reports[0].Findings) != 1 {
		t.Fatalf("later check ran: %+v", reports)
	}
}
