// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"errors"
)

// claudeNoteKind marks a channel notification as an informational relay
// note rather than a message to handle.
const claudeNoteKind = "relay_note"

// WriteNote writes text to the Claude session as a channel notification
// marked as a note. The text is relay-generated, never peer text.
func (notifier ClaudeChannelNotifier) WriteNote(ctx context.Context, text string) error {
	return notifier.writer.Notify(ctx, ClaudeChannelMethod, claudeChannelParams{Content: text, Meta: map[string]string{"kind": claudeNoteKind}})
}

// errNoOpenClaudeSession means the registered Claude session is not open.
var errNoOpenClaudeSession = errors.New("the registered Claude session is not open")

// SendNote forwards a note to the bridge of the registered Claude session,
// after the same launch checks as an offer.
func (router ClaudeSessionRouter) SendNote(ctx context.Context, text string) error {
	pid, err := router.locator.OwnerPID(router.sessionID)
	switch {
	case err != nil:
		return err
	case pid <= 0:
		return errNoOpenClaudeSession
	}
	if err := router.checkLaunch(pid); err != nil {
		return err
	}
	path := router.path(pid)
	if err := CheckSocketPath(path); err != nil {
		return err
	}
	return NewForwardingNotifier(path, router.socket).SendNote(ctx, text)
}
