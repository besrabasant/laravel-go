// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
)

// errClaudePrintMode refuses to self-register a one-shot print process.
var errClaudePrintMode = errors.New("the parent Claude Code process runs in print mode (-p/--print)")

// claudeSessionOfProcess reads which session an interactive Claude Code
// process has open. Adapter: providersession.ClaudeSessionRegistryProbe.
type claudeSessionOfProcess interface {
	SessionOfProcess(pid int) (providersession.SessionID, error)
}

// claudeParentSession is the Claude [liveTargetLocator]: Claude Code starts
// the bridge as its own stdio child, so the parent process's registry entry
// names the session the bridge serves. The parent must be interactive both
// in its registry entry and on its command line, so a claude -p or SDK
// process can never take the registration.
type claudeParentSession struct {
	registry  claudeSessionOfProcess
	launch    livesession.ClaudeLaunchCheck
	parentPID int
}

// LocateOwnSession returns the parent's open interactive session.
func (locator claudeParentSession) LocateOwnSession(context.Context) (LiveSessionRegistration, error) {
	launch, err := locator.launch.Launch(locator.parentPID)
	if err == nil && launch.PrintMode {
		err = errClaudePrintMode
	}
	if err != nil {
		return LiveSessionRegistration{}, err
	}
	session, err := locator.registry.SessionOfProcess(locator.parentPID)
	if err != nil {
		return LiveSessionRegistration{}, fmt.Errorf("find the Claude Code session of process %d: %w", locator.parentPID, err)
	}
	id, err := replydelivery.ParseWorkingSessionID(string(session))
	return LiveSessionRegistration{ClaudeSessionID: id, Channels: claudeChannelsFor(launch)}, err
}

// claudeChannelsFor pushes through the development channel when the session
// loads it, and otherwise offers through the file the session watches.
func claudeChannelsFor(launch livesession.ClaudeLaunch) []LiveChannel {
	if launch.DevelopmentChannels {
		return []LiveChannel{LiveChannelClaude}
	}
	return []LiveChannel{LiveChannelWatch}
}
