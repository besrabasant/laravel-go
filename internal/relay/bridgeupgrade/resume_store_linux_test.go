// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"strings"
	"testing"
)

// TestSavedSessionIsTakenOnce hands a state through the inherited
// descriptor and checks it is read back and then forgotten.
func TestSavedSessionIsTakenOnce(t *testing.T) {
	saveSession(t, []byte("rest"))
	taken, err := TakeResumeState()
	if err != nil || taken == nil || string(taken.Unread) != "rest" {
		t.Fatalf("TakeResumeState = %+v, %v", taken, err)
	}
	if again, err := TakeResumeState(); again != nil || err != nil {
		t.Fatal("the saved session was handed out twice")
	}
}

// saveSession saves an initialized session with unread input and names it
// in this process's environment, as the next image would see it.
func saveSession(t *testing.T, unread []byte) {
	t.Helper()
	state, err := NewResumeState(request(t, 1, "initialize"), request(t, 0, "notifications/initialized"), unread)
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := InheritedResumeStore{}.Save(state)
	if err != nil {
		t.Fatal(err)
	}
	key, value, _ := strings.Cut(handoff.Environment, "=")
	t.Setenv(key, value)
}
