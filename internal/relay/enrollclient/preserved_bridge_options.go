// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"strings"
)

// liveSessionFlagPrefix marks the bridge options a user adds to the
// agent-relay entry by hand (--live-session-delivery, --live-session-peer,
// --live-session-claim-timeout). Re-enrollment rewrites the entry, so these
// are carried over instead of silently turning live delivery off.
const liveSessionFlagPrefix = "live-session-"

// liveSessionValueFlags take a value, given as --name=value or --name value.
var liveSessionValueFlags = map[string]bool{"live-session-peer": true, "live-session-claim-timeout": true}

// preservedLiveSessionOptions returns the live-session options of the
// client's current entry, in their original order.
//
// Example: [... "--live-session-delivery" "--live-session-peer" "12"] keeps
// "--live-session-delivery" "--live-session-peer" "12".
func preservedLiveSessionOptions(configuration clientConfiguration) []string {
	read := entryReaders[configuration.client]
	if read == nil {
		return nil
	}
	return liveSessionOptions(read(configuration.home).Args)
}

// liveSessionOptions filters arguments down to the live-session options.
func liveSessionOptions(arguments []string) []string {
	var kept []string
	for index := 0; index < len(arguments); index++ {
		name, inline := flagName(arguments[index])
		if !strings.HasPrefix(name, liveSessionFlagPrefix) {
			continue
		}
		kept = append(kept, arguments[index])
		if !inline && liveSessionValueFlags[name] && index+1 < len(arguments) {
			index++
			kept = append(kept, arguments[index])
		}
	}
	return kept
}

// flagName returns an option's name without dashes and whether its value is
// inline (--name=value); a non-option returns "".
func flagName(argument string) (string, bool) {
	if !strings.HasPrefix(argument, "-") {
		return "", false
	}
	name, _, inline := strings.Cut(strings.TrimLeft(argument, "-"), "=")
	return name, inline
}
