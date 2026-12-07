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
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(0)).Offer(t.Context(), sampleLiveMessage)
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

// TestCodexNeedsOneWindowAndOneThreadInTheDirectory refuses a push when
// two Codex windows, or two loaded top-level threads, share the directory:
// the push could land in the thread another window shows.
func TestCodexNeedsOneWindowAndOneThreadInTheDirectory(t *testing.T) {
	twoWindows := startFakeAppServer(t)
	target := CodexTarget{Thread: "thread-1", SocketPath: twoWindows.socketPath}
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(2)).Offer(t.Context(), sampleLiveMessage)
	if !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) || twoWindows.sawMethod("thread/resume") {
		t.Fatalf("two windows: %v", err)
	}
	twoThreads := startFakeAppServer(t)
	clear(twoThreads.cwds)
	if err := offerToFakeThread(t, twoThreads); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) || twoThreads.sawMethod("thread/resume") {
		t.Fatalf("two threads: %v", err)
	}
}
