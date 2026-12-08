// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"errors"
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
// that gate admits it and that it still asks the user for approvals, or,
// for a thread without approvals, that the user allow-listed this sender
// (gate.unprotectedAllowed). thread/resume also subscribes this connection,
// which turn/start needs. An approval setting it cannot read counts as
// unattended and is refused even for allow-listed senders, except a new
// thread with no rollout yet, which is simply not reachable until its first
// turn.
func requireAttendedThread(ctx context.Context, conn AppServerConnection, gate codexThreadGate) (codexProtection, error) {
	if err := gate.requireOpen(ctx, conn); err != nil {
		return codexAttended, err
	}
	settings, err := resumeForSettings(ctx, conn, gate.thread)
	switch {
	case err != nil:
		return codexAttended, err
	case settings.attended():
		return codexAttended, nil
	case gate.unprotectedAllowed:
		return codexUnprotectedAllowed, nil
	}
	return codexAttended, fmt.Errorf("%w: Codex thread runs without user approvals", replydelivery.ErrLiveSessionUnprotected)
}

// resumeForSettings runs thread/resume and classifies its failure: no
// rollout yet is unavailable, anything else unprotected.
func resumeForSettings(ctx context.Context, conn AppServerConnection, thread CodexThreadID) (codexApprovalSettings, error) {
	var settings codexApprovalSettings
	err := conn.Call(ctx, "thread/resume", codexResumeParams{ThreadID: string(thread), ExcludeTurns: true}, &settings)
	var rejected AppServerError
	if errors.As(err, &rejected) && rejected.Reason == ReasonNoRollout {
		return settings, fmt.Errorf("%w: the Codex thread has no turn yet", replydelivery.ErrLiveSessionUnavailable)
	}
	if err != nil {
		return settings, fmt.Errorf("%w: read the Codex thread's approval policy: %w", replydelivery.ErrLiveSessionUnprotected, err)
	}
	return settings, nil
}
