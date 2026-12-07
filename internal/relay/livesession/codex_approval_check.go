// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"app/internal/relay/replydelivery"
)

// codexApprovalsReviewer is who answers a thread's approval requests.
type codexApprovalsReviewer string

// codexUserReviewer is the only reviewer that is the user.
const codexUserReviewer codexApprovalsReviewer = "user"

// codexAskingPolicies are the approval policies that ask the user before
// an action leaves the sandbox. "never" and the granular object form are
// not accepted: the relay does not parse which granular prompts are off.
var codexAskingPolicies = []string{"untrusted", "on-request"}

// codexConfinedSandboxes are the sandbox types that keep a turn confined.
// "dangerFullAccess" (written "danger-full-access" in config files) and
// "externalSandbox" (Codex runs unsandboxed, trusting an outer sandbox) are
// refused.
var codexConfinedSandboxes = []string{"readOnly", "workspaceWrite"}

// codexSandbox is the type of a thread's sandbox policy.
type codexSandbox struct {
	Type string `json:"type"`
}

// codexApprovalSettings is the part of a thread/resume reply that says who
// approves the thread's actions and how far they reach. The policy is a
// string or a granular object, so it stays raw; only a known asking string
// is accepted.
//
// Example: {"approvalPolicy":"on-request","approvalsReviewer":"user","sandbox":{"type":"workspaceWrite"}}
type codexApprovalSettings struct {
	ApprovalPolicy    json.RawMessage        `json:"approvalPolicy"`
	ApprovalsReviewer codexApprovalsReviewer `json:"approvalsReviewer"`
	Sandbox           codexSandbox           `json:"sandbox"`
}

// attended reports whether the user approves the thread's actions: an
// asking policy, the user as reviewer (absent defaults to the user, per the
// schema), and a confined sandbox.
func (settings codexApprovalSettings) attended() bool {
	var policy string
	asks := json.Unmarshal(settings.ApprovalPolicy, &policy) == nil && slices.Contains(codexAskingPolicies, policy)
	reviewer := settings.ApprovalsReviewer == "" || settings.ApprovalsReviewer == codexUserReviewer
	return asks && reviewer && slices.Contains(codexConfinedSandboxes, settings.Sandbox.Type)
}

// codexResumeParams rejoins a running thread to read its settings, without
// overriding any of them and without its turn history.
type codexResumeParams struct {
	ThreadID     string `json:"threadId"`
	ExcludeTurns bool   `json:"excludeTurns"`
}

// requireAttendedThread checks, before anything is written to the thread,
// that it is loaded, takes direct turn input, and still asks the user for
// approvals. thread/resume also subscribes this connection, which turn/start
// needs. An approval setting it cannot read counts as unattended.
func requireAttendedThread(ctx context.Context, conn AppServerConnection, thread CodexThreadID) error {
	if err := requireOpenThread(ctx, conn, thread); err != nil {
		return err
	}
	var settings codexApprovalSettings
	if err := conn.Call(ctx, "thread/resume", codexResumeParams{ThreadID: string(thread), ExcludeTurns: true}, &settings); err != nil {
		return fmt.Errorf("%w: read the Codex thread's approval policy: %w", replydelivery.ErrLiveSessionUnprotected, err)
	}
	if !settings.attended() {
		return fmt.Errorf("%w: Codex thread runs without user approvals", replydelivery.ErrLiveSessionUnprotected)
	}
	return nil
}

// requireOpenThread refuses a thread the daemon has not loaded, so resuming
// it never loads a closed thread from disk, and one the daemon says does not
// take direct turn input. Both reads are read-only.
func requireOpenThread(ctx context.Context, conn AppServerConnection, thread CodexThreadID) error {
	loaded, err := codexThreadLoaded(ctx, conn, thread)
	if err != nil {
		return fmt.Errorf("%w: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if !loaded {
		return fmt.Errorf("%w: Codex thread is not open", replydelivery.ErrLiveSessionUnavailable)
	}
	summary, err := readCodexThread(ctx, conn, thread)
	if err != nil || !summary.acceptsDirectInput() {
		return fmt.Errorf("%w: Codex thread does not take direct input", replydelivery.ErrLiveSessionUnavailable)
	}
	return nil
}
