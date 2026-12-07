// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package commands

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/console"
)

// claudeLiveRegistration registers the test Claude session for peers 12 and 15.
var claudeLiveRegistration = []string{"--installation-id=install-claude", "--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--peer=12", "--peer=15", "--yes"}

// TestLiveSessionCommandsRegisterShowAndClear runs the user's commands for
// an enrolled Claude installation and checks the stored file is owner-only.
func TestLiveSessionCommandsRegisterShowAndClear(t *testing.T) {
	enrollTestInstallations(t)
	if _, err := runWorkingSessionCommand(t, &RelayAgentLiveSessionRegister{}, claudeLiveRegistration...); err != nil {
		t.Fatal(err)
	}
	assertLiveFileOwnerOnly(t, "install-claude")
	shown, err := runWorkingSessionCommand(t, &RelayAgentLiveSessionShow{}, "--installation-id=install-claude")
	if err != nil || !strings.Contains(shown, "12, 15") || !strings.Contains(shown, "claude-channel") {
		t.Fatalf("show = %q, %v", shown, err)
	}
	if _, err := runWorkingSessionCommand(t, &RelayAgentLiveSessionClear{}, "--installation-id=install-claude"); err != nil {
		t.Fatal(err)
	}
	if shown, _ = runWorkingSessionCommand(t, &RelayAgentLiveSessionShow{}, "--installation-id=install-claude"); !strings.Contains(shown, "No live session") {
		t.Fatalf("show after clear = %q", shown)
	}
}

// TestLiveSessionRegistrationRefusesUnsafeTargets refuses an installation
// that is not enrolled, a path-like ID, no peer, a channel of another
// provider, and a Codex registration without its socket.
func TestLiveSessionRegistrationRefusesUnsafeTargets(t *testing.T) {
	enrollTestInstallations(t)
	for _, arguments := range [][]string{
		{"--installation-id=unknown", "--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--peer=12"},
		{"--installation-id=../escape", "--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--peer=12"},
		{"--installation-id=install-claude", "--session-id=3f1c2a4e-1111-4222-8333-944455556666"},
		{"--installation-id=install-claude", "--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--peer=12", "--channel=codex-app-server"},
		{"--installation-id=install-codex", "--thread-id=thread-1", "--peer=12"},
		{"--installation-id=install-claude", "--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--peer=12", "--channel=desktop", "--channel=desktop"},
	} {
		arguments = append(arguments, "--yes")
		if _, err := runWorkingSessionCommand(t, &RelayAgentLiveSessionRegister{}, arguments...); err == nil {
			t.Errorf("registration %v accepted", arguments)
		}
	}
}

// TestLiveSessionRegistrationNeedsConfirmation refuses a registration with
// no terminal and no --yes (such as a session running the command through a
// shell tool), and one the user declines.
func TestLiveSessionRegistrationNeedsConfirmation(t *testing.T) {
	enrollTestInstallations(t)
	withoutYes := claudeLiveRegistration[:len(claudeLiveRegistration)-1]
	if _, err := runWorkingSessionCommand(t, &RelayAgentLiveSessionRegister{}, withoutYes...); !errors.Is(err, errLiveRegistrationNeedsTerminal) {
		t.Fatalf("registration without a terminal = %v", err)
	}
	declining := &RelayAgentLiveSessionRegister{interactive: func(*console.Console) bool { return true }}
	if _, err := runWorkingSessionCommand(t, declining, withoutYes...); !errors.Is(err, errLiveRegistrationDeclined) {
		t.Fatalf("unanswered confirmation = %v", err)
	}
	if shown, _ := runWorkingSessionCommand(t, &RelayAgentLiveSessionShow{}, "--installation-id=install-claude"); !strings.Contains(shown, "No live session") {
		t.Fatalf("show after refusals = %q", shown)
	}
}

// TestCodexLiveSessionRegistrationNeedsAnOwnerOnlySocket accepts a socket
// the user owns in a private directory.
func TestCodexLiveSessionRegistrationNeedsAnOwnerOnlySocket(t *testing.T) {
	enrollTestInstallations(t)
	socket := ownerOnlyTestSocket(t)
	arguments := []string{"--installation-id=install-codex", "--thread-id=thread-1", "--codex-socket=" + socket, "--peer=12", "--channel=codex-app-server", "--channel=desktop", "--yes"}
	if _, err := runWorkingSessionCommand(t, &RelayAgentLiveSessionRegister{}, arguments...); err != nil {
		t.Fatal(err)
	}
	assertLiveFileOwnerOnly(t, "install-codex")
}

// ownerOnlyTestSocket listens on a Unix socket in a short private directory.
func ownerOnlyTestSocket(t *testing.T) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "cs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	listener, err := net.Listen("unix", filepath.Join(directory, "app.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return filepath.Join(directory, "app.sock")
}

// assertLiveFileOwnerOnly checks the stored registration's permissions.
func assertLiveFileOwnerOnly(t *testing.T, installationID string) {
	t.Helper()
	path := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "agent-relay", "watcher", installationID+".live-session.json")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("registration file %s: %v, %v", path, info, err)
	}
}
