// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"

	"github.com/gofrs/flock"
)

// withRegistrationLock runs change while holding an exclusive flock on the
// registration's sibling .lock file, so a read, check and write or remove by
// one registrant never interleaves with another's. Readers that only load
// the registration do not lock: every write replaces the file atomically.
func (store LiveSessionFile) withRegistrationLock(change func() error) error {
	lock := flock.New(store.path + ".lock")
	if err := lock.Lock(); err != nil {
		return fmt.Errorf("lock live session registration: %w", err)
	}
	defer func() { _ = lock.Unlock() }()
	return change()
}
