// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package commands

import (
	"errors"
	"strings"
	"testing"
)

// TestDeliveryCommandsConfigureShowAndClear configures full turns and Codex
// unprotected pushes, shows them, and clears them back to the defaults.
func TestDeliveryCommandsConfigureShowAndClear(t *testing.T) {
	directory := enrollTestInstallations(t)
	configure := []string{"--installation-id=install-codex", "--background-mode=full", "--background-directory=" + directory,
		"--background-peer=12", "--allow-unprotected-live", "--unprotected-live-peer=15", "--yes"}
	if _, err := runWorkingSessionCommand(t, &RelayAgentDeliveryConfigure{}, configure...); err != nil {
		t.Fatal(err)
	}
	shown, err := runWorkingSessionCommand(t, &RelayAgentDeliveryShow{}, "--installation-id=install-codex")
	if err != nil || !strings.Contains(shown, "full") || !strings.Contains(shown, directory) || !strings.Contains(shown, "15") {
		t.Fatalf("show = %q, %v", shown, err)
	}
	if _, err := runWorkingSessionCommand(t, &RelayAgentDeliveryClear{}, "--installation-id=install-codex"); err != nil {
		t.Fatal(err)
	}
	if shown, _ = runWorkingSessionCommand(t, &RelayAgentDeliveryShow{}, "--installation-id=install-codex"); !strings.Contains(shown, "relay_only") {
		t.Fatalf("show after clear = %q", shown)
	}
}

// TestDeliveryConfigureRefusesUnsafeSettings refuses unprotected pushes for
// Claude, peers without the opt-in, full mode without peers, and an
// installation that is not enrolled.
func TestDeliveryConfigureRefusesUnsafeSettings(t *testing.T) {
	directory := enrollTestInstallations(t)
	for _, arguments := range [][]string{
		{"--installation-id=install-claude", "--allow-unprotected-live", "--unprotected-live-peer=12"},
		{"--installation-id=install-codex", "--unprotected-live-peer=12"},
		{"--installation-id=install-codex", "--background-mode=full", "--background-directory=" + directory},
		{"--installation-id=unknown", "--background-mode=relay_only"},
	} {
		if _, err := runWorkingSessionCommand(t, &RelayAgentDeliveryConfigure{}, append(arguments, "--yes")...); err == nil {
			t.Errorf("configuration %v accepted", arguments)
		}
	}
}

// TestDeliveryConfigureNeedsConfirmation refuses without a terminal or --yes.
func TestDeliveryConfigureNeedsConfirmation(t *testing.T) {
	enrollTestInstallations(t)
	_, err := runWorkingSessionCommand(t, &RelayAgentDeliveryConfigure{}, "--installation-id=install-codex", "--allow-unprotected-live", "--unprotected-live-peer=12")
	if !errors.Is(err, errDeliveryNeedsTerminal) {
		t.Fatalf("configure without a terminal = %v", err)
	}
}
