// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"fmt"
	"slices"

	"app/internal/relay/livesession"
)

// Selection outcomes that keep the bridge waiting or registering nothing.
var (
	errCodexThreadAmbiguous   = errors.New("more than one Codex thread could be this bridge's")
	errCodexThreadMissing     = errors.New("no loaded Codex thread runs in this bridge's directory")
	errCodexThreadUnconfirmed = errors.New("waiting for a second read that names the same Codex thread")
	errCodexThreadPreexisting = errors.New("only a thread loaded before this bridge started matches; waiting for a new one")
)

// codexThreadSelection picks the thread a Codex bridge serves from
// successive daemon snapshots (a state machine fed one snapshot per
// attempt). The first snapshot fixes the threads loaded when the bridge
// started. A single new matching thread is preferred, since Codex starts a
// thread's MCP servers as it loads the thread; a single pre-existing match
// is accepted only after patience reads with no new one. Either way the same
// thread must be named by two reads in a row, and several candidates are
// always refused.
type codexThreadSelection struct {
	baseline []livesession.CodexThreadID
	started  bool
	previous livesession.CodexThreadID
	reads    int
	patience int
}

// observe feeds one snapshot and returns the chosen thread or why there is
// none yet.
func (selection *codexThreadSelection) observe(snapshot livesession.CodexThreadSnapshot) (livesession.CodexThreadID, error) {
	selection.reads++
	if !selection.started {
		selection.baseline, selection.started = snapshot.Loaded, true
	}
	candidate, preexisting, err := selection.candidate(snapshot.Matches)
	stable := err == nil && candidate == selection.previous
	selection.previous = candidate
	if err == nil && !stable {
		err = errCodexThreadUnconfirmed
	}
	if err == nil && preexisting && selection.reads < selection.patience {
		err = errCodexThreadPreexisting
	}
	return candidate, err
}

// candidate names the single preferred match: a new thread first, then an
// earlier one; several of either kind are ambiguous.
func (selection *codexThreadSelection) candidate(matches []livesession.CodexThreadID) (livesession.CodexThreadID, bool, error) {
	fresh, old := selection.split(matches)
	switch {
	case len(fresh) == 1:
		return fresh[0], false, nil
	case len(fresh) > 1 || len(old) > 1:
		return "", false, fmt.Errorf("%w: %d new and %d earlier threads match", errCodexThreadAmbiguous, len(fresh), len(old))
	case len(old) == 1:
		return old[0], true, nil
	}
	return "", false, errCodexThreadMissing
}

// split separates threads loaded after the bridge's first read from those
// loaded before it.
func (selection *codexThreadSelection) split(matches []livesession.CodexThreadID) (fresh, old []livesession.CodexThreadID) {
	for _, id := range matches {
		if slices.Contains(selection.baseline, id) {
			old = append(old, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	return fresh, old
}
