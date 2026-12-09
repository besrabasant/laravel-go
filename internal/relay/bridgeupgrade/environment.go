// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"slices"
	"strings"
)

// WithEnvironmentEntry returns a copy of environment in which entry
// ("KEY=value") replaces every earlier value of KEY. execve(2) passes
// duplicates through, and a Go program reads the first one, so an entry
// must replace rather than follow the old value.
//
// Example:
//
//	env := WithEnvironmentEntry(os.Environ(), "AGENT_RELAY_SESSION_PID=4242")
func WithEnvironmentEntry(environment []string, entry string) []string {
	key, _, _ := strings.Cut(entry, "=")
	kept := slices.DeleteFunc(slices.Clone(environment), func(existing string) bool {
		return strings.HasPrefix(existing, key+"=")
	})
	return append(kept, entry)
}
