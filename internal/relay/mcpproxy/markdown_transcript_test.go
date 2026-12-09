// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "testing"

// TestTranscriptsAreMarkdown keeps links and line breaks, keeps plain
// text readable, never lets a peer's HTML render, and keeps names plain.
func TestTranscriptsAreMarkdown(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"plain text", receivedTranscript("Codex", "done"), "**From Codex:**\n\n> done"},
		{"link", receivedTranscript("Codex", "See [PR 29](https://example.test/pr/29)"), "**From Codex:**\n\n> See [PR 29](https://example.test/pr/29)"},
		{"lines", sentTranscript([]string{"Codex"}, "one\n\ntwo\n"), "**To Codex:**\n\n> one\n>\n> two"},
		{"html", receivedTranscript("Codex", "<img src=x onerror=alert(1)>"), "**From Codex:**\n\n> \\<img src=x onerror=alert(1)>"},
		{"name", receivedTranscript("a**b](x)", "hi"), "**From a\\*\\*b\\](x):**\n\n> hi"},
		{"empty", receivedTranscript("Codex", ""), "**From Codex:** " + unavailableText},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
