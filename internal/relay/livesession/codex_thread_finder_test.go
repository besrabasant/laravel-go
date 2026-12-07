// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"slices"
	"testing"
)

// snapshotOf reads the fake daemon for directory.
func snapshotOf(t *testing.T, server *fakeAppServer, directory string) CodexThreadSnapshot {
	t.Helper()
	finder := NewCodexThreadFinder(WebSocketAppServerDialer{}, LinkedOwnerOnlySocket{})
	snapshot, err := finder.Snapshot(t.Context(), server.socketPath, directory)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// TestCodexSnapshotMatchesOnlyPushableThreadsInTheDirectory lists every
// loaded thread, matches by directory, drops ephemeral threads and threads
// without direct input, and only ever calls read methods.
func TestCodexSnapshotMatchesOnlyPushableThreadsInTheDirectory(t *testing.T) {
	server := startFakeAppServer(t)
	clear(server.cwds)
	if snapshot := snapshotOf(t, server, "/home/user/project/"); len(snapshot.Loaded) != 2 || len(snapshot.Matches) != 2 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if snapshot := snapshotOf(t, server, "/home/user/other"); len(snapshot.Matches) != 0 {
		t.Fatalf("other directory matched %v", snapshot.Matches)
	}
	server.results["thread/read"] = threadReadResult(server.frames, "/home/user/project", false)
	if snapshot := snapshotOf(t, server, "/home/user/project"); len(snapshot.Matches) != 0 {
		t.Fatalf("thread without direct input matched %v", snapshot.Matches)
	}
	assertReadOnly(t, server)
}

// TestCodexSnapshotSkipsEphemeralThreads never offers a thread Codex does
// not keep on disk.
func TestCodexSnapshotSkipsEphemeralThreads(t *testing.T) {
	server := startFakeAppServer(t)
	ephemeral := threadReadResult(server.frames, "/home/user/project", true)
	ephemeral["thread"].(map[string]any)["ephemeral"] = true
	server.results["thread/read"] = ephemeral
	if snapshot := snapshotOf(t, server, "/home/user/project"); len(snapshot.Matches) != 0 {
		t.Fatalf("ephemeral thread matched %v", snapshot.Matches)
	}
}

// assertReadOnly checks that discovery sent only the handshake and reads.
func assertReadOnly(t *testing.T, server *fakeAppServer) {
	t.Helper()
	allowed := []string{"initialize", "initialized", "thread/loaded/list", "thread/read"}
	for _, message := range server.messages() {
		if method, _ := message["method"].(string); !slices.Contains(allowed, method) {
			t.Fatalf("discovery called %v", method)
		}
	}
}
