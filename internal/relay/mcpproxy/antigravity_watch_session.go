// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "context"

// antigravityWatchSession is the Antigravity [liveTargetLocator]. Antigravity
// exposes no session the relay can check or push into, so its registration
// names only the watch-file channel: messages are offered while the
// session's own watch command holds the watcher lock, and go to background
// turns at once otherwise.
type antigravityWatchSession struct{}

// LocateOwnSession returns the watch-file registration.
func (antigravityWatchSession) LocateOwnSession(context.Context) (LiveSessionRegistration, error) {
	return LiveSessionRegistration{Channels: []LiveChannel{LiveChannelWatch}}, nil
}
