// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"time"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/services"
)

// RelayEnrollmentList prints pending owner-approval requests without exposing device codes.
type RelayEnrollmentList struct{}

// Name returns the command name for listing pending enrollment requests.
func (*RelayEnrollmentList) Name() string { return "relay:enrollment:list" }

// Description explains that the command lists pending approval requests.
func (*RelayEnrollmentList) Description() string { return "List pending agent enrollment requests" }

// Flags defines no additional options for listing enrollments.
func (*RelayEnrollmentList) Flags(*flag.FlagSet) {}

// Run reads pending requests from the enrollment service and prints safe approval details.
func (*RelayEnrollmentList) Run(ctx context.Context, c *console.Console) error {
	requests, err := services.From(ctx).Enrollment.Pending(ctx)
	if err != nil {
		return err
	}
	printPendingEnrollments(c, requests)
	return nil
}

// printPendingEnrollments displays only user codes and request metadata, never device secrets.
func printPendingEnrollments(c *console.Console, requests []relay.EnrollmentRequest) {
	if len(requests) == 0 {
		c.Line("No pending enrollment requests.")
		return
	}
	for _, request := range requests {
		c.Linef("%s  %-12s  %-24s  %s  expires %s", request.UserCode, request.Client, request.Name, request.State, request.ExpiresAt.Format(time.RFC3339))
	}
}

// RelayEnrollmentApprove approves one pending request identified by its owner-visible code.
type RelayEnrollmentApprove struct {
	code string // Short confirmation code shown by the enrolling agent.
}

// Name returns the command name for approving one enrollment request.
func (*RelayEnrollmentApprove) Name() string { return "relay:enrollment:approve" }

// Description explains that approval releases a one-time credential to the agent.
func (*RelayEnrollmentApprove) Description() string {
	return "Approve a pending agent enrollment request"
}

// Flags binds the required owner-visible enrollment code.
func (command *RelayEnrollmentApprove) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.code, "code", "", "User code shown by the agent")
}

// Run approves the request and confirms the client receives its one-time token automatically.
func (command *RelayEnrollmentApprove) Run(ctx context.Context, c *console.Console) error {
	return finishEnrollmentDecision(ctx, c, command.code, true)
}

// RelayEnrollmentReject rejects one pending request identified by its owner-visible code.
type RelayEnrollmentReject struct {
	code string // Short confirmation code shown by the enrolling agent.
}

// Name returns the command name for rejecting one enrollment request.
func (*RelayEnrollmentReject) Name() string { return "relay:enrollment:reject" }

// Description explains that rejection prevents one-time credential issuance.
func (*RelayEnrollmentReject) Description() string {
	return "Reject a pending agent enrollment request"
}

// Flags binds the required owner-visible enrollment code.
func (command *RelayEnrollmentReject) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.code, "code", "", "User code shown by the agent")
}

// Run rejects the pending request and reports its user-visible code.
func (command *RelayEnrollmentReject) Run(ctx context.Context, c *console.Console) error {
	return finishEnrollmentDecision(ctx, c, command.code, false)
}

// finishEnrollmentDecision applies an approval or rejection and prints the resulting state.
func finishEnrollmentDecision(ctx context.Context, c *console.Console, code string, approve bool) error {
	if code == "" {
		return errors.New("--code is required")
	}
	if approve {
		return approveEnrollmentRequest(ctx, c, code)
	}
	return rejectEnrollmentRequest(ctx, c, code)
}

// approveEnrollmentRequest releases the single-use token only after owner approval.
func approveEnrollmentRequest(ctx context.Context, c *console.Console, code string) error {
	request, err := services.From(ctx).Enrollment.Approve(ctx, code)
	if err != nil {
		return err
	}
	c.Successf("Approved %s enrollment for %q (%s). The agent will receive its one-time token automatically.", request.Client, request.Name, request.UserCode)
	return nil
}

// rejectEnrollmentRequest prevents issuance of the one-time token for the selected request.
func rejectEnrollmentRequest(ctx context.Context, c *console.Console, code string) error {
	request, err := services.From(ctx).Enrollment.Reject(ctx, code)
	if err != nil {
		return err
	}
	c.Successf("Rejected enrollment request %s.", request.UserCode)
	return nil
}

// RelayEnrollmentPrune removes expired request records after their configured retention window.
type RelayEnrollmentPrune struct {
	retention time.Duration // Additional time expired requests remain available for audit.
}

// Name returns the command name for pruning expired enrollment records.
func (*RelayEnrollmentPrune) Name() string { return "relay:enrollment:prune" }

// Description states that pruning applies only after the retention period.
func (*RelayEnrollmentPrune) Description() string {
	return "Remove expired enrollment records past the retention period"
}

// Flags binds the post-expiry retention period.
func (command *RelayEnrollmentPrune) Flags(flags *flag.FlagSet) {
	flags.DurationVar(&command.retention, "retention", 24*time.Hour, "Keep expired enrollment records for this duration")
}

// Run deletes expired enrollment records and reports the count.
func (command *RelayEnrollmentPrune) Run(ctx context.Context, c *console.Console) error {
	deleted, err := services.From(ctx).Enrollment.Prune(ctx, command.retention)
	if err != nil {
		return err
	}
	c.Successf("Removed %d expired enrollment records.", deleted)
	return nil
}
