// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"os"
	"path/filepath"
	"testing"

	"app/internal/relay"
)

// TestConfigureRequiresExplicitDraftMLSOptIn confirms refusal occurs before any token write.
func TestConfigureRequiresExplicitDraftMLSOptIn(t *testing.T) {
	store := memoryCredentialStore{}
	_, err := ConfigureWithStore("codex", "https://relay.example.test", "secret-value", "/opt/agent-relay", "install-04", store, false)
	if err == nil || hasCredential(store, "install-04") {
		t.Fatal("draft MLS setup was accepted or stored a credential without opt-in")
	}
}

// TestReenrollmentPreservesInstallationIdentity verifies replacement tokens retain local MLS state identity.
func TestReenrollmentPreservesInstallationIdentity(t *testing.T) {
	store := memoryCredentialStore{}
	setupCodexInstallation(t, store, "old-token", "install-old")
	installationID, err := ConfigureWithStore("codex", "https://relay.example.test", "new-token", "/opt/agent-relay", "install-new", store, true)
	assertReenrollmentResult(t, installationID, err, store)
}

// setupCodexInstallation creates a registered local identity before testing token replacement.
func setupCodexInstallation(t *testing.T, store memoryCredentialStore, token, installationID string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	if _, err := ConfigureWithStore("codex", "https://relay.example.test", token, "/opt/agent-relay", installationID, store, true); err != nil {
		t.Fatal(err)
	}
}

// assertReenrollmentResult checks stable identity, token replacement, and absence of unused credentials.
func assertReenrollmentResult(t *testing.T, id string, err error, store memoryCredentialStore) {
	t.Helper()
	if err != nil || id != "install-old" || store[id] != "new-token" || hasCredential(store, "install-new") {
		t.Fatalf("reenrollment result = (%q, %v), store = %#v", id, err, store)
	}
}

// TestFailedReenrollmentRestoresPreviousCredential confirms failed MCP writes roll back the replacement token.
func TestFailedReenrollmentRestoresPreviousCredential(t *testing.T) {
	store := memoryCredentialStore{"install-old": "old-token"}
	prepareInvalidCodexConfig(t)
	_, err := ConfigureWithStore("codex", "https://relay.example.test", "new-token", "/opt/agent-relay", "install-new", store, true)
	assertOldCredentialRestored(t, err, store)
}

// prepareInvalidCodexConfig writes a registered identity and malformed TOML to force a client config failure.
func prepareInvalidCodexConfig(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeTestFile(t, installationRegistryPath(home), `{"codex":"install-old"}`)
	writeTestFile(t, filepath.Join(home, ".codex", "config.toml"), "invalid = [")
}

// assertOldCredentialRestored checks that failed re-enrollment kept the previous token only.
func assertOldCredentialRestored(t *testing.T, err error, store memoryCredentialStore) {
	t.Helper()
	if err == nil || store["install-old"] != "old-token" || hasCredential(store, "install-new") {
		t.Fatalf("failed re-enrollment result = (%v, %#v)", err, store)
	}
}

// TestInstallationIDForClientUsesTheLocalRegistry resolves only enrolled client identities.
func TestInstallationIDForClientUsesTheLocalRegistry(t *testing.T) {
	prepareInstallationRegistry(t)
	assertRegisteredInstallationIDs(t)
}

// prepareInstallationRegistry writes a protected local record for Codex's stable installation ID.
func prepareInstallationRegistry(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeTestFile(t, installationRegistryPath(home), `{"codex":"codex-installation-01"}`)
}

// assertRegisteredInstallationIDs checks both present and absent local registrations.
func assertRegisteredInstallationIDs(t *testing.T) {
	t.Helper()
	id, err := InstallationIDForClient(relay.ClientCodex)
	if err != nil || id != "codex-installation-01" {
		t.Fatalf("Codex installation = (%q, %v)", id, err)
	}
	if _, err := InstallationIDForClient(relay.ClientClaude); err == nil {
		t.Fatal("unregistered Claude client was accepted")
	}
}

// TestLoadTokenRejectsInvalidInstallationIDBeforeStoreAccess rejects namespace traversal identifiers.
func TestLoadTokenRejectsInvalidInstallationIDBeforeStoreAccess(t *testing.T) {
	if _, err := LoadToken(memoryCredentialStore{}, "bad id"); err == nil {
		t.Fatal("invalid installation ID was accepted")
	}
}

// hasCredential checks key presence separately from token contents in map-backed test stores.
func hasCredential(store memoryCredentialStore, installationID string) bool {
	_, exists := store[installationID]
	return exists
}

// TestReadInstallationsRejectsInvalidCredentialIdentifiers fails closed on unsafe persisted IDs.
func TestReadInstallationsRejectsInvalidCredentialIdentifiers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installations.json")
	if err := os.WriteFile(path, []byte(`{"codex":"bad id"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readInstallations(path); err == nil {
		t.Fatal("unsafe registry identifier was accepted")
	}
}
