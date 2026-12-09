// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"strings"
)

// liveSessionFlagPrefix marks the live-session bridge options
// (--live-session-delivery, --live-session-peer,
// --live-session-claim-timeout) that setup replaces as a set.
const liveSessionFlagPrefix = "live-session-"

// bridgeCommand is the subcommand every agent-relay entry runs.
const bridgeCommand = "relay:agent:proxy"

// liveSessionValueFlags take a value, given as --name=value or --name value.
var liveSessionValueFlags = map[string]bool{"live-session-peer": true, "live-session-claim-timeout": true}

// enrollmentOptions are the options bridgeArguments writes itself, and
// whether each takes a value; every other option in an entry was added by
// a person and is kept when the entry is rewritten.
var enrollmentOptions = map[string]bool{"url": true, "installation-id": true, "client": true, "allow-experimental-pq-mls": false}

// preservedBridgeOptions returns the options of the client's current entry
// that enrollment does not set itself, in their original order, so
// re-enrolling or refreshing keeps hand-added options such as
// --reply-from-working-session and --live-session-peer=12.
func preservedBridgeOptions(configuration clientConfiguration) []string {
	read := entryReaders[configuration.client]
	if read == nil {
		return nil
	}
	return handAddedOptions(read(configuration.home).Args)
}

// handAddedOptions drops the bridge command and the enrollment options
// (with their values) from arguments and keeps everything else.
//
// Example: ["relay:agent:proxy" "--url" "https://r" "--reply-from-working-session"]
// keeps ["--reply-from-working-session"].
func handAddedOptions(arguments []string) []string {
	kept := make([]string, 0, len(arguments))
	for index := 0; index < len(arguments); index++ {
		name, inline := flagName(arguments[index])
		takesValue, owned := enrollmentOptions[name]
		switch {
		case arguments[index] == bridgeCommand:
		case !owned:
			kept = append(kept, arguments[index])
		case takesValue && !inline:
			index++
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
