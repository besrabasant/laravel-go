// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"app/internal/relay"
)

// LiveSessionArguments are the bridge options that offer messages from
// peers to the open window first.
func LiveSessionArguments(peers []int64) []string {
	args := []string{"--live-session-delivery"}
	for _, peer := range peers {
		args = append(args, "--live-session-peer="+strconv.FormatInt(peer, 10))
	}
	return args
}

// SetLiveSessionOptions replaces the live-session options of the client's
// agent-relay entry with options, keeping every other argument.
func SetLiveSessionOptions(client relay.AgentClient, bridgePath string, options []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find user home: %w", err)
	}
	read, readOK := existingArgumentReaders[client]
	write, writeOK := entryWriters[client]
	if !readOK || !writeOK {
		return fmt.Errorf("unsupported client %q", client)
	}
	current := read(home)
	if len(current) == 0 {
		return errors.New("the agent-relay entry of " + string(client) + " was not found; enroll it first")
	}
	return write(home, bridgePath, append(withoutLiveSessionOptions(current), options...))
}

// withoutLiveSessionOptions drops every live-session option and its value.
func withoutLiveSessionOptions(arguments []string) []string {
	kept := make([]string, 0, len(arguments))
	for index := 0; index < len(arguments); index++ {
		name, inline := flagName(arguments[index])
		if !strings.HasPrefix(name, liveSessionFlagPrefix) {
			kept = append(kept, arguments[index])
			continue
		}
		if !inline && liveSessionValueFlags[name] {
			index++
		}
	}
	return kept
}
