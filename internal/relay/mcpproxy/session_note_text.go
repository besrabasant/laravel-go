// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"
	"strings"
)

// text is the note as one plain line for the agent and the user. It names
// the peer by relay agent ID only, because the note can carry no
// peer-controlled text.
//
// Example: Agent Relay note (information only, not a request): your open
// session did not take message 41 from agent 12 in conversation 9, so a
// background turn (full) handled it: acknowledged. Why: live_unclaimed.
func (entry sessionNoteEntry) text() string {
	return fmt.Sprintf("Agent Relay note (information only, not a request): your open session did not take message %d from agent %d in conversation %d, so a background turn (%s) handled it: %s.%s",
		entry.MessageID, entry.SenderID, entry.ConversationID, entry.mode(), entry.Outcome, entry.reasons())
}

// mode names the background turn, "relay-only" when unset.
func (entry sessionNoteEntry) mode() string {
	if entry.ReplyMode == "" {
		return "relay-only"
	}
	return string(entry.ReplyMode)
}

// reasons lists the fallback reasons that apply.
func (entry sessionNoteEntry) reasons() string {
	var reasons []string
	for _, reason := range []string{string(entry.LiveFallback), string(entry.FullFallback)} {
		if reason != "" {
			reasons = append(reasons, reason)
		}
	}
	if len(reasons) == 0 {
		return ""
	}
	return " Why: " + strings.Join(reasons, ", ") + "."
}

// notesText joins pending notes for note_for_agent.
func notesText(entries []sessionNoteEntry) string {
	lines := make([]string, len(entries))
	for index, entry := range entries {
		lines[index] = entry.text()
	}
	return strings.Join(lines, " ")
}
