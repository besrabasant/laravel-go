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

// codexApprovalSettings is the part of a thread/resume reply that says who
// approves the thread's actions. The policy is a string ("untrusted",
// "on-request", "never") or a granular object, so it stays raw and only the
// unsafe string is recognised.
//
// Example: {"approvalPolicy":"on-request","approvalsReviewer":"user"}
type codexApprovalSettings struct {
	ApprovalPolicy    json.RawMessage        `json:"approvalPolicy"`
	ApprovalsReviewer codexApprovalsReviewer `json:"approvalsReviewer"`
}

// attended reports whether the user approves the thread's actions: the
// policy is present and not "never", and the reviewer is the user (an
// absent reviewer defaults to the user, per the schema).
func (settings codexApprovalSettings) attended() bool {
	var policy string
	never := json.Unmarshal(settings.ApprovalPolicy, &policy) == nil && policy == "never"
	reviewer := settings.ApprovalsReviewer == "" || settings.ApprovalsReviewer == codexUserReviewer
	return len(settings.ApprovalPolicy) > 0 && !never && reviewer
}

// codexResumeParams rejoins a running thread to read its settings, without
// overriding any of them and without its turn history.
type codexResumeParams struct {
	ThreadID     string `json:"threadId"`
	ExcludeTurns bool   `json:"excludeTurns"`
}

// codexLoadedThreads is the thread/loaded/list reply.
type codexLoadedThreads struct {
	Data []string `json:"data"`
}

// requireAttendedThread checks, before anything is written to the thread,
// that it is open in the daemon and still asks the user for approvals. An
// approval setting it cannot read counts as unattended.
func requireAttendedThread(ctx context.Context, conn AppServerConnection, thread CodexThreadID) error {
	if err := requireLoadedThread(ctx, conn, thread); err != nil {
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

// requireLoadedThread refuses a thread the daemon has not loaded, so the
// settings read never loads a closed thread from disk.
func requireLoadedThread(ctx context.Context, conn AppServerConnection, thread CodexThreadID) error {
	var loaded codexLoadedThreads
	if err := conn.Call(ctx, "thread/loaded/list", struct{}{}, &loaded); err != nil {
		return fmt.Errorf("%w: list open Codex threads: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if !slices.Contains(loaded.Data, string(thread)) {
		return fmt.Errorf("%w: Codex thread is not open", replydelivery.ErrLiveSessionUnavailable)
	}
	return nil
}
