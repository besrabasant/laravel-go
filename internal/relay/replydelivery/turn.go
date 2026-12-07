// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

// FreshTurn is one per-conversation background turn. A non-empty Fallback
// means replying from the working session was enabled but not possible;
// the launcher must then tell the agent to say in its reply that it
// answered without the working-session context.
type FreshTurn struct {
	// Message is the inbox item the turn handles.
	Message Message
	// Fallback is why no fork ran, or [FallbackNone] when fresh turns are
	// the configured mode.
	Fallback FallbackReason
}

// ForkedTurn is one reply turn that forks the registered working session.
type ForkedTurn struct {
	// Message is the inbox item the turn handles.
	Message Message
	// Session is the registered working session to fork.
	Session WorkingSession
}
