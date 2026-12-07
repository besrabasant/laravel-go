// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"bytes"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// TestWorkingSessionCommandsRegisterShowAndClear runs the user's commands
// against an enrolled Claude installation in a temporary home.
func TestWorkingSessionCommandsRegisterShowAndClear(t *testing.T) {
	directory := enrollTestInstallations(t)
	register := []string{"--installation-id=install-claude", "--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--directory=" + directory, "--peer=12", "--peer=15"}
	if _, err := runWorkingSessionCommand(t, &RelayAgentWorkingSessionRegister{}, register...); err != nil {
		t.Fatal(err)
	}
	shown, err := runWorkingSessionCommand(t, &RelayAgentWorkingSessionShow{}, "--installation-id=install-claude")
	if err != nil || !strings.Contains(shown, directory) || !strings.Contains(shown, "12, 15") {
		t.Fatalf("show = %q, %v", shown, err)
	}
	if _, err := runWorkingSessionCommand(t, &RelayAgentWorkingSessionClear{}, "--installation-id=install-claude"); err != nil {
		t.Fatal(err)
	}
	if shown, _ = runWorkingSessionCommand(t, &RelayAgentWorkingSessionShow{}, "--installation-id=install-claude"); !strings.Contains(shown, "No working session") {
		t.Fatalf("show after clear = %q", shown)
	}
}

// TestWorkingSessionRegistrationRefusesUnsafeTargets refuses Codex, an
// installation that is not enrolled, a missing peer, and a peer name.
func TestWorkingSessionRegistrationRefusesUnsafeTargets(t *testing.T) {
	directory := enrollTestInstallations(t)
	session := []string{"--session-id=3f1c2a4e-1111-4222-8333-944455556666", "--directory=" + directory}
	for _, extra := range [][]string{
		{"--installation-id=install-codex", "--peer=12"},
		{"--installation-id=../escape", "--peer=12"},
		{"--installation-id=install-claude"},
		{"--installation-id=install-claude", "--peer=codex"},
	} {
		if _, err := runWorkingSessionCommand(t, &RelayAgentWorkingSessionRegister{}, append(extra, session...)...); err == nil {
			t.Errorf("registration %v accepted", extra)
		}
	}
}

// enrollTestInstallations sets a temporary home and cache with enrolled
// Claude and Codex installations and returns a resolved project directory.
func enrollTestInstallations(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	registry := filepath.Join(home, ".config", "agent-relay", "installations.json")
	if os.MkdirAll(filepath.Dir(registry), 0700) != nil || os.WriteFile(registry, []byte(`{"claude":"install-claude","codex":"install-codex"}`), 0600) != nil {
		t.Fatal("write installation registry")
	}
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

// flaggedCommand is a console command that declares options.
type flaggedCommand interface {
	laravel.Command
	Flags(flags *flag.FlagSet)
}

// runWorkingSessionCommand parses the arguments into the command, runs it,
// and returns its standard output.
func runWorkingSessionCommand(t *testing.T, command flaggedCommand, arguments ...string) (string, error) {
	t.Helper()
	flags := flag.NewFlagSet(command.Name(), flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	command.Flags(flags)
	if err := flags.Parse(arguments); err != nil {
		return "", err
	}
	var output bytes.Buffer
	err := command.Run(t.Context(), console.New(strings.NewReader(""), &output, &output))
	return output.String(), err
}
