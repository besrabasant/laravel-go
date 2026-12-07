// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"errors"
	"testing"

	"app/internal/relay/replydelivery"
)

// confined is a sandbox the relay accepts, so each case below fails only on
// the setting it names.
var confined = map[string]any{"type": "workspaceWrite"}

// unattendedThreads are thread/resume replies that must refuse the push.
var unattendedThreads = map[string]any{
	"policy never":        map[string]any{"approvalPolicy": "never", "approvalsReviewer": "user", "sandbox": confined},
	"automatic reviewer":  map[string]any{"approvalPolicy": "on-request", "approvalsReviewer": "auto_review", "sandbox": confined},
	"guardian reviewer":   map[string]any{"approvalPolicy": "untrusted", "approvalsReviewer": "guardian_subagent", "sandbox": confined},
	"policy not reported": map[string]any{"approvalsReviewer": "user", "sandbox": map[string]any{"type": "readOnly"}},
	"granular policy": map[string]any{"approvalPolicy": map[string]any{"granular": map[string]any{"rules": true, "sandbox_approval": true, "mcp_elicitations": true}},
		"approvalsReviewer": "user", "sandbox": map[string]any{"type": "readOnly"}},
	"full access":          map[string]any{"approvalPolicy": "on-request", "approvalsReviewer": "user", "sandbox": map[string]any{"type": "dangerFullAccess"}},
	"config spelling":      map[string]any{"approvalPolicy": "on-request", "approvalsReviewer": "user", "sandbox": map[string]any{"type": "danger-full-access"}},
	"external sandbox":     map[string]any{"approvalPolicy": "untrusted", "approvalsReviewer": "user", "sandbox": map[string]any{"type": "externalSandbox"}},
	"sandbox not reported": map[string]any{"approvalPolicy": "on-request", "approvalsReviewer": "user"},
}

// TestCodexRefusesAThreadWithoutUserApprovals never starts a turn on a
// thread whose actions run without the user's approval.
func TestCodexRefusesAThreadWithoutUserApprovals(t *testing.T) {
	for name, settings := range unattendedThreads {
		server := startFakeAppServer(t)
		server.results["thread/resume"] = settings
		err := offerToFakeThread(t, server)
		if !errors.Is(err, replydelivery.ErrLiveSessionUnprotected) || server.sawMethod("turn/start") {
			t.Errorf("%s: err %v, turn started %v", name, err, server.sawMethod("turn/start"))
		}
	}
}

// TestCodexSkipsAThreadThatIsNotOpen never reads the settings of a closed
// thread, because that read would load it.
func TestCodexSkipsAThreadThatIsNotOpen(t *testing.T) {
	server := startFakeAppServer(t)
	server.results["thread/loaded/list"] = map[string]any{"data": []string{"another-thread"}}
	err := offerToFakeThread(t, server)
	if !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) || server.sawMethod("thread/resume") || server.sawMethod("turn/start") {
		t.Fatalf("closed thread: %v", err)
	}
}

// TestCodexSkipsAThreadWithoutDirectInput never resumes a loaded thread
// the daemon says takes no direct turn input.
func TestCodexSkipsAThreadWithoutDirectInput(t *testing.T) {
	server := startFakeAppServer(t)
	server.results["thread/read"] = threadReadResult(server.frames, "/home/user/project", false)
	err := offerToFakeThread(t, server)
	if !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) || server.sawMethod("thread/resume") || server.sawMethod("turn/start") {
		t.Fatalf("no direct input: %v", err)
	}
}

// offerToFakeThread offers the sample message to thread-1 on server.
func offerToFakeThread(t *testing.T, server *fakeAppServer) error {
	t.Helper()
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, openWindow{}).Offer(t.Context(), sampleLiveMessage)
	return err
}

// sawMethod reports whether the server received a message for method.
func (server *fakeAppServer) sawMethod(method string) bool {
	for _, message := range server.messages() {
		if message["method"] == method {
			return true
		}
	}
	return false
}
