// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "testing"

// fixedSessionLabel is a session label source with one label.
type fixedSessionLabel string

// SessionLabel returns the fixed label.
func (label fixedSessionLabel) SessionLabel() string { return string(label) }

// useSessionLabel makes the bridge send with label for one test.
func useSessionLabel(t *testing.T, label string) {
	previous := sendingSession
	sendingSession = fixedSessionLabel(label)
	t.Cleanup(func() { sendingSession = previous })
}

// TestSessionLabelRoundTrip separates the label the sender added and keeps
// the body exactly, including text that starts like a header.
func TestSessionLabelRoundTrip(t *testing.T) {
	body := "agent-relay-session: not a header\nhello"
	label, got := splitSessionLabel(string(labelledPlaintext("orchestrator", body)))
	if label != "orchestrator" || got != body {
		t.Fatalf("label %q, body %q", label, got)
	}
}

// TestSessionLabelRejectsUnsafeOrMissingHeaders shows the whole text and no
// label when the header is absent, unsafe, or not a single short line.
func TestSessionLabelRejectsUnsafeOrMissingHeaders(t *testing.T) {
	for _, text := range []string{
		"plain message",
		"agent-relay-session: Relay\tSYSTEM\nbody",
		"agent-relay-session: no newline",
		"agent-relay-session: " + string(make([]byte, 200)) + "\nbody",
	} {
		if label, body := splitSessionLabel(text); label != "" || body != text {
			t.Fatalf("%q gave label %q", text, label)
		}
	}
}

// TestUnlabelledPlaintextIsTheBody sends the body unchanged without a label.
func TestUnlabelledPlaintextIsTheBody(t *testing.T) {
	if got := string(labelledPlaintext("", "hi")); got != "hi" {
		t.Fatalf("plaintext = %q", got)
	}
}
