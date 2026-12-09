// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"strconv"
	"strings"
)

// liveSessionPeerFlag is the option naming one live-session peer.
const liveSessionPeerFlag = "--live-session-peer"

// LiveSessionPeers returns the agent IDs of the entry's
// --live-session-peer options, given as --live-session-peer=12 or
// --live-session-peer 12; values that are not IDs are skipped.
func LiveSessionPeers(arguments []string) []int64 {
	var peers []int64
	for index, argument := range arguments {
		value, inline := strings.CutPrefix(argument, liveSessionPeerFlag+"=")
		if !inline && argument == liveSessionPeerFlag && index+1 < len(arguments) {
			value = arguments[index+1]
		} else if !inline {
			continue
		}
		if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
			peers = append(peers, id)
		}
	}
	return peers
}
