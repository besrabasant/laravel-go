// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgescan

import (
	"bufio"
	"strings"
	"testing"
)

// TestHolderOfSkipsWaitersAndOtherFiles returns the granted holder of the
// matching file only.
func TestHolderOfSkipsWaitersAndOtherFiles(t *testing.T) {
	locks := "1: FLOCK  ADVISORY  WRITE 111 08:02:99 0 EOF\n" +
		"2: -> FLOCK  ADVISORY  WRITE 222 103:0a:1234 0 EOF\n" +
		"2: FLOCK  ADVISORY  WRITE 333 103:0a:1234 0 EOF\n"
	key := lockKey{major: 0x103, minor: 0x0a, inode: 1234}
	if pid := holderOf(bufio.NewScanner(strings.NewReader(locks)), key); pid != 333 {
		t.Fatalf("holder = %d, want 333", pid)
	}
}
