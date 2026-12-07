// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"errors"
	"testing"

	"app/internal/relay/replydelivery"
)

// TestCodexSkipsAThreadNoWindowHasOpen never resumes or starts a turn on a
// loaded thread whose window is closed: the daemon would run it headless.
func TestCodexSkipsAThreadNoWindowHasOpen(t *testing.T) {
	server := startFakeAppServer(t)
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, closedWindow{}).Offer(t.Context(), sampleLiveMessage)
	if !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) || server.sawMethod("thread/resume") || server.sawMethod("turn/start") {
		t.Fatalf("closed window: %v", err)
	}
}

// TestCodexNewThreadWithoutRolloutIsUnavailable maps only the no-rollout
// resume failure to unavailable; any other resume failure stays
// unprotected, and neither starts a turn.
func TestCodexNewThreadWithoutRolloutIsUnavailable(t *testing.T) {
	for message, want := range map[string]error{
		"no rollout found for thread id thread-1": replydelivery.ErrLiveSessionUnavailable,
		"internal error": replydelivery.ErrLiveSessionUnprotected,
	} {
		server := startFakeAppServer(t)
		server.failures["thread/resume"] = message
		if err := offerToFakeThread(t, server); !errors.Is(err, want) || server.sawMethod("turn/start") {
			t.Errorf("%q: %v", message, err)
		}
	}
}
