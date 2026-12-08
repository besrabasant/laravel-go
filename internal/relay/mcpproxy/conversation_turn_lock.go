// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"

	"github.com/gofrs/flock"

	"app/internal/relay/replydelivery"
)

// conversationFileLocks is the [replydelivery.ConversationTurnLock] adapter:
// a non-blocking flock on <installation>.conversation-<id>.lock in the
// owner-only watcher directory. The descriptor is close-on-exec, so provider
// processes never inherit the lock; it is released when the watcher
// releases it or exits.
type conversationFileLocks struct {
	files autonomousWatcherFiles
}

// newConversationFileLocks locks conversations of one installation.
func newConversationFileLocks(files autonomousWatcherFiles) conversationFileLocks {
	return conversationFileLocks{files: files}
}

// TryLockConversation takes the conversation's lock without waiting.
func (locks conversationFileLocks) TryLockConversation(conversation replydelivery.ConversationID) (replydelivery.ConversationLease, bool, error) {
	lock := flock.New(locks.files.conversationLockPath(conversation))
	acquired, err := lock.TryLock()
	if err != nil {
		return nil, false, fmt.Errorf("lock relay conversation: %w", err)
	}
	if !acquired {
		return nil, false, nil
	}
	return conversationFileLease{lock: lock}, true, nil
}

// conversationFileLease releases one held conversation lock.
type conversationFileLease struct {
	lock *flock.Flock
}

// Release unlocks the conversation. The lock file is kept: removing it
// would let a concurrent locker hold a lock on an unlinked file.
func (lease conversationFileLease) Release() error {
	return lease.lock.Unlock()
}
