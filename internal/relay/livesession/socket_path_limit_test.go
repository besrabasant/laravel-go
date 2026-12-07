// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/relay/replydelivery"
)

// longSocketDirectory returns an existing directory whose path is length
// bytes long.
func longSocketDirectory(t *testing.T, length int) string {
	t.Helper()
	base := shortTempDir(t)
	directory := filepath.Join(base, strings.Repeat("d", length-len(base)-1))
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	return directory
}

// TestLongSocketPathsAreRefused refuses a socket whose own path, or only
// its temporary bind path, is over the limit, on both the listening and the
// forwarding side.
func TestLongSocketPathsAreRefused(t *testing.T) {
	for _, path := range []string{
		filepath.Join(longSocketDirectory(t, 100), "s.sock"),
		filepath.Join(longSocketDirectory(t, 90), "s.sock"),
	} {
		if _, err := ListenOwnerOnly(path); !errors.Is(err, ErrSocketPathTooLong) {
			t.Errorf("listen on %d bytes: %v", len(path), err)
		}
		router := NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 4242}, channelsLaunch(true), "registered", func(int) string { return path }, OwnerOnlySocket{})
		if _, err := router.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) {
			t.Errorf("forward to %d bytes: %v", len(path), err)
		}
	}
	if err := CheckSocketPath(filepath.Join(longSocketDirectory(t, 80), "s.sock")); err != nil {
		t.Fatalf("an 80-byte directory was refused: %v", err)
	}
}
