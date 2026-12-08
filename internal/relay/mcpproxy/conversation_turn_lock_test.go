// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "testing"

// TestConversationLockContention checks that a second holder is refused
// until the first releases, and that conversations lock independently.
func TestConversationLockContention(t *testing.T) {
	locks := newConversationFileLocks(newAutonomousWatcherFiles(t.TempDir(), "install-1"))
	first, acquired, err := locks.TryLockConversation(9)
	if err != nil || !acquired {
		t.Fatalf("first lock: %v %v", acquired, err)
	}
	if _, acquired, err := locks.TryLockConversation(9); err != nil || acquired {
		t.Fatalf("second lock acquired=%v err=%v", acquired, err)
	}
	other, acquired, _ := locks.TryLockConversation(10)
	if !acquired {
		t.Fatal("another conversation was blocked")
	}
	_ = other.Release()
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	if again, acquired, _ := locks.TryLockConversation(9); !acquired {
		t.Fatal("released lock not available")
	} else {
		_ = again.Release()
	}
}
