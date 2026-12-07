// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"fmt"

	"app/internal/relay/replydelivery"
)

// errManualLiveSession means the user registered a session by hand; a
// bridge's self-registration never replaces it.
var errManualLiveSession = errors.New("a manual live-session registration is in place; self-registration skipped")

// RegisterOwnLiveSession stores a bridge's self-registration under the
// registration lock. It replaces no registration at all or another bridge's
// self-registration, and refuses a manual one or an unreadable file.
func (store LiveSessionFile) RegisterOwnLiveSession(own LiveSessionRegistration) error {
	own.Source = LiveRegistrationSelf
	return store.withRegistrationLock(func() error {
		current, err := store.CurrentRegistration()
		switch {
		case errors.Is(err, replydelivery.ErrNoLiveSession):
		case err != nil:
			return fmt.Errorf("keep the existing live-session registration: %w", err)
		case current.Source == LiveRegistrationManual:
			return errManualLiveSession
		}
		return store.write(own)
	})
}

// ClearOwnLiveSession removes the registration only while it is the
// self-registration with own's ID, under the registration lock, so a bridge
// that exits never clears a registration written after its own.
func (store LiveSessionFile) ClearOwnLiveSession(own LiveSessionRegistration) error {
	return store.withRegistrationLock(func() error {
		current, err := store.CurrentRegistration()
		if err != nil || current.Source != LiveRegistrationSelf || current.ID != own.ID {
			return nil
		}
		return store.removeRegistration()
	})
}

// RestoreOwnLiveSession puts a withdrawn self-registration back, under the
// registration lock, only while no registration at all is stored, so it
// never displaces one written since.
func (store LiveSessionFile) RestoreOwnLiveSession(own LiveSessionRegistration) error {
	own.Source = LiveRegistrationSelf
	return store.withRegistrationLock(func() error {
		if _, err := store.CurrentRegistration(); !errors.Is(err, replydelivery.ErrNoLiveSession) {
			return nil
		}
		return store.write(own)
	})
}
