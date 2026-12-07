// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// LiveRegistrationSource says who wrote a live-session registration.
type LiveRegistrationSource string

const (
	// LiveRegistrationManual is a registration made with the
	// relay:agent:live-session:register command. A bridge never replaces it.
	LiveRegistrationManual LiveRegistrationSource = "manual"
	// LiveRegistrationSelf is a registration a bridge made for its own
	// session from its --live-session-peer arguments.
	LiveRegistrationSelf LiveRegistrationSource = "self"
)

// valid reports whether source is one of the two known values.
func (source LiveRegistrationSource) valid() bool {
	return source == LiveRegistrationManual || source == LiveRegistrationSelf
}

// LiveRegistrationID names one bridge start's self-registration, so the
// bridge removes only the registration it wrote: 128 random bits in hex.
type LiveRegistrationID string

// newLiveRegistrationID draws a fresh registration ID.
func newLiveRegistrationID() (LiveRegistrationID, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate live registration ID: %w", err)
	}
	return LiveRegistrationID(hex.EncodeToString(random)), nil
}

// valid reports whether id has the form newLiveRegistrationID produces.
func (id LiveRegistrationID) valid() bool {
	decoded, err := hex.DecodeString(string(id))
	return err == nil && len(decoded) == 16
}
