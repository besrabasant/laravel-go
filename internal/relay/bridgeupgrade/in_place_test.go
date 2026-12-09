// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"errors"
	"slices"
	"testing"
)

// errExecFailed stands in for a failed execve(2).
var errExecFailed = errors.New("exec failed")

// TestReplaceStartsTheNewImageWithTheSavedSession stops the workers, saves
// the frozen session and names it in the new image's environment.
func TestReplaceStartsTheNewImageWithTheSavedSession(t *testing.T) {
	upgrade, _, store, image, stopped := fakeUpgrade(nil, nil)
	if err := upgrade.Replace(); err != nil {
		t.Fatal(err)
	}
	if !*stopped || string(store.saved.Unread) != "unread" {
		t.Fatalf("workers stopped %v, saved %+v", *stopped, store.saved)
	}
	if !slices.Contains(image.environment, "HANDOFF=7") || !slices.Contains(image.environment, "KEEP=1") || slices.Contains(image.environment, "HANDOFF=old") {
		t.Fatalf("environment = %v", image.environment)
	}
}

// TestFailedExecLeavesTheSessionRunning thaws the session and frees the
// saved state, so the caller can fall back to the child handover.
func TestFailedExecLeavesTheSessionRunning(t *testing.T) {
	upgrade, session, store, _, _ := fakeUpgrade(nil, errExecFailed)
	if err := upgrade.Replace(); !errors.Is(err, errExecFailed) {
		t.Fatalf("Replace = %v", err)
	}
	if session.thawed != 1 || !store.released {
		t.Fatalf("thawed %d, released %v", session.thawed, store.released)
	}
}

// TestBusySessionKeepsItsWorkers neither stops workers nor replaces the
// image while a request waits for an answer.
func TestBusySessionKeepsItsWorkers(t *testing.T) {
	upgrade, _, store, image, stopped := fakeUpgrade(ErrBusy, nil)
	if err := upgrade.Replace(); !errors.Is(err, ErrBusy) {
		t.Fatalf("Replace = %v", err)
	}
	if *stopped || store.saved != nil || image.environment != nil {
		t.Fatal("a busy session was moved")
	}
}

// fakeUpgrade wires an upgrade to fakes that fail with the given errors.
func fakeUpgrade(freezeErr, execErr error) (InPlaceUpgrade, *fakeSession, *fakeStore, *fakeImage, *bool) {
	session := &fakeSession{err: freezeErr}
	store, image, stopped := &fakeStore{}, &fakeImage{err: execErr}, new(bool)
	upgrade := InPlaceUpgrade{Session: session, Store: store, Image: image,
		Environment: []string{"KEEP=1", "HANDOFF=old"}, StopWorkers: func() { *stopped = true }}
	return upgrade, session, store, image, stopped
}

// fakeSession freezes to a fixed state or fails.
type fakeSession struct {
	err    error
	thawed int
}

// Freeze returns a state with unread input, or the configured error.
func (session *fakeSession) Freeze() (ResumeState, error) {
	return ResumeState{Unread: []byte("unread")}, session.err
}

// Thaw counts calls.
func (session *fakeSession) Thaw() { session.thawed++ }

// fakeStore records the saved state and its release.
type fakeStore struct {
	saved    *ResumeState
	released bool
}

// Save records state and hands out HANDOFF=7.
func (store *fakeStore) Save(state ResumeState) (ResumeHandoff, error) {
	store.saved = &state
	return ResumeHandoff{Environment: "HANDOFF=7", Release: func() { store.released = true }}, nil
}

// fakeImage records the environment it was started with.
type fakeImage struct {
	environment []string
	err         error
}

// Replace records environment and returns the configured error.
func (image *fakeImage) Replace(environment []string) error {
	image.environment = environment
	return image.err
}
