// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"errors"
)

// errInPlaceUnsupported means this platform cannot replace a bridge's image.
var errInPlaceUnsupported = errors.New("replacing the bridge's process image is supported on Linux only")

// FreezableSession is the agent's session as the in-place upgrade needs it.
// Freeze stops all traffic and returns the state a new image resumes from,
// or [ErrBusy]; Thaw restarts traffic. Adapter: [StdioConnection].
type FreezableSession interface {
	Freeze() (ResumeState, error)
	Thaw()
}

// ResumeStore hands a [ResumeState] to the next image. Adapter:
// [InheritedResumeStore].
type ResumeStore interface {
	Save(state ResumeState) (ResumeHandoff, error)
}

// ImageReplacer replaces this process's image, keeping its PID and open
// standard streams; it returns only on failure. Adapter: [ProcessImage].
type ImageReplacer interface {
	Replace(environment []string) error
}

// ResumeHandoff tells the next image where its state is.
type ResumeHandoff struct {
	// Environment is the KEY=value entry the next image reads.
	Environment string
	// Release frees the saved state when the image was not replaced.
	Release func()
}

// InPlaceUpgrade moves a bridge onto a newly installed binary by replacing
// its own process image, so no forwarding process stays behind. It freezes
// the session, stops the bridge's workers (watchers, listeners and
// registrations the new image takes over), saves the session and replaces
// the image. A busy session is left running with its workers untouched;
// after any other failure the session runs again but the workers stay
// stopped, so the caller can fall back to the child handover.
type InPlaceUpgrade struct {
	Session     FreezableSession
	Store       ResumeStore
	Image       ImageReplacer
	Environment []string // the next image's environment, without the handoff
	StopWorkers func()
}

// Replace replaces the process image; it returns only when it could not.
func (upgrade InPlaceUpgrade) Replace() error {
	state, err := upgrade.Session.Freeze()
	if err != nil {
		return err
	}
	defer upgrade.Session.Thaw()
	upgrade.StopWorkers()
	return upgrade.replaceWith(state)
}

// replaceWith saves state and starts the new image with it.
func (upgrade InPlaceUpgrade) replaceWith(state ResumeState) error {
	handoff, err := upgrade.Store.Save(state)
	if err != nil {
		return err
	}
	defer handoff.Release()
	return upgrade.Image.Replace(WithEnvironmentEntry(upgrade.Environment, handoff.Environment))
}
