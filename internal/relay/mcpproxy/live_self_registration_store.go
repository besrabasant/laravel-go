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
		current, err := store.storedRegistration()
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
		if _, mine := store.ownStored(own); !mine {
			return nil
		}
		return store.removeRegistration()
	})
}

// WithdrawOwnLiveSession marks the bridge's own registration withdrawn,
// under the registration lock; any other record is left alone.
func (store LiveSessionFile) WithdrawOwnLiveSession(own LiveSessionRegistration) error {
	return store.setOwnWithdrawn(own, true)
}

// RestoreOwnLiveSession re-activates the bridge's own withdrawn
// registration. A registration the user cleared is gone, and one written
// since has another ID, so neither is ever brought back or displaced.
func (store LiveSessionFile) RestoreOwnLiveSession(own LiveSessionRegistration) error {
	return store.setOwnWithdrawn(own, false)
}

// setOwnWithdrawn rewrites the own record when its state differs.
func (store LiveSessionFile) setOwnWithdrawn(own LiveSessionRegistration, withdrawn bool) error {
	return store.withRegistrationLock(func() error {
		current, mine := store.ownStored(own)
		if !mine || current.Withdrawn == withdrawn {
			return nil
		}
		current.Withdrawn = withdrawn
		return store.write(current)
	})
}

// ownStored reads the record and reports whether it is the
// self-registration with own's ID; the caller holds the lock.
func (store LiveSessionFile) ownStored(own LiveSessionRegistration) (LiveSessionRegistration, bool) {
	current, err := store.storedRegistration()
	return current, err == nil && current.Source == LiveRegistrationSelf && current.ID == own.ID
}
