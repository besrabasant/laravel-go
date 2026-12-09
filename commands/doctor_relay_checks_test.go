// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import "testing"

// TestURLArgumentReadsBothForms finds the relay in either flag form.
func TestURLArgumentReadsBothForms(t *testing.T) {
	spaced := urlArgument([]string{"relay:agent:proxy", "--url", "http://a", "--client", "codex"})
	inline := urlArgument([]string{"--url=http://b"})
	if spaced != "http://a" || inline != "http://b" || urlArgument(nil) != "" {
		t.Fatalf("spaced %q, inline %q", spaced, inline)
	}
}
