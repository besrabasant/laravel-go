// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// ErrNoWorkingSession is returned by [WorkingSessions] adapters when the
// user has not registered a working session (or cleared it).
var ErrNoWorkingSession = errors.New("no working session is registered")

// ErrWorkingDirectoryMissing is returned by [WorkingSessions] adapters when
// the registered directory no longer exists or is not a directory.
var ErrWorkingDirectoryMissing = errors.New("registered working directory is missing")

// ErrForkNotStarted is wrapped by [WorkingSessionForker] adapters when the
// fork process ended before the provider reported a started session, for
// example because the session ID is unknown to it. Nothing was said to the
// peer, so the core falls back to a fresh turn in the same attempt.
var ErrForkNotStarted = errors.New("working session fork did not start")

// canonicalUUID matches the 8-4-4-4-12 hexadecimal UUID form only. Braced,
// URN, and unhyphenated forms are rejected so a value can never be read as
// a CLI option or a provider thread name.
var canonicalUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// WorkingSessionID is a provider session ID that has passed
// [ParseWorkingSessionID]. It is passed to provider CLIs as a positional or
// option value, so only canonical UUIDs are representable.
type WorkingSessionID string

// ParseWorkingSessionID accepts a canonical UUID and rejects everything
// else, in particular values that start with "-" and could be taken for a
// CLI option.
//
// Example:
//
//	id, err := replydelivery.ParseWorkingSessionID("3f1c2a4e-1111-4222-8333-944455556666")
func ParseWorkingSessionID(raw string) (WorkingSessionID, error) {
	if !canonicalUUID.MatchString(raw) {
		return "", fmt.Errorf("working session ID must be a UUID such as 3f1c2a4e-1111-4222-8333-944455556666")
	}
	return WorkingSessionID(raw), nil
}

// WorkingSession is the agent's own interactive provider session that reply
// turns fork, as registered by the user. Directory is the absolute,
// symlink-resolved path the session runs in; adapters validate it, because
// the core does not touch the file system.
type WorkingSession struct {
	// ID is the provider session to fork.
	ID WorkingSessionID
	// Directory is the session's working directory; Claude Code finds a
	// session by the project directory it runs in.
	Directory string
	// AllowedPeers are the only senders a fork may answer.
	AllowedPeers PeerAllowlist
	// RegisteredAt is when the user registered the session.
	RegisteredAt time.Time
}
