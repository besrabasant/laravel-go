// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"os"
	"path/filepath"
	"testing"
)

// linkToFakeSocket links a fresh owner-only directory's link name to the
// fake daemon's socket, like ~/.codex/app-server-control/.
func linkToFakeSocket(t *testing.T, target string) string {
	t.Helper()
	link := filepath.Join(shortTempDir(t), "app-server-control.sock")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

// TestLinkedSocketFollowsOneOwnedLink accepts the Codex layout and returns
// the target to dial.
func TestLinkedSocketFollowsOneOwnedLink(t *testing.T) {
	server := startFakeAppServer(t)
	link := linkToFakeSocket(t, server.socketPath)
	if got, err := (LinkedOwnerOnlySocket{}).Resolve(link); err != nil || got != server.socketPath {
		t.Fatalf("resolve = %q, %v", got, err)
	}
	target := CodexTarget{Thread: "thread-1", SocketPath: link}
	if _, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, openWindow{}).Offer(t.Context(), sampleLiveMessage); err != nil {
		t.Fatalf("offer through link: %v", err)
	}
}

// TestLinkedSocketRefusesUnsafeLinks refuses a link in a directory others
// can write and a chain of two links.
func TestLinkedSocketRefusesUnsafeLinks(t *testing.T) {
	server := startFakeAppServer(t)
	shared := linkToFakeSocket(t, server.socketPath)
	chained := linkToFakeSocket(t, linkToFakeSocket(t, server.socketPath))
	if err := os.Chmod(filepath.Dir(shared), 0777); err != nil {
		t.Fatal(err)
	}
	for name, link := range map[string]string{"shared link directory": shared, "two links": chained} {
		if _, err := (LinkedOwnerOnlySocket{}).Resolve(link); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// TestLinkedSocketRefusesAnExposedTarget refuses a link to a socket in a
// directory others can write.
func TestLinkedSocketRefusesAnExposedTarget(t *testing.T) {
	server := startFakeAppServer(t)
	exposed := linkToFakeSocket(t, server.socketPath)
	if err := os.Chmod(filepath.Dir(server.socketPath), 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := (LinkedOwnerOnlySocket{}).Resolve(exposed); err == nil {
		t.Error("link to a socket in a shared directory accepted")
	}
}
