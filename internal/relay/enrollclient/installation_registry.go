// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"app/internal/relay"
)

// ClientForInstallationID resolves which local agent client owns an installation token.
func ClientForInstallationID(installationID string) (relay.AgentClient, error) {
	if err := validateInstallationID(installationID); err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	return clientForInstallation(home, installationID)
}

// clientForInstallation looks up an installation ID in the protected host-local registry.
func clientForInstallation(home, installationID string) (relay.AgentClient, error) {
	installations, err := readInstallations(installationRegistryPath(home))
	if err != nil {
		return "", err
	}
	for client, id := range installations {
		if id == installationID {
			return relay.AgentClient(client), nil
		}
	}
	return "", fmt.Errorf("no agent client is registered for this installation")
}

// installationRegistryPath returns the per-user location of client installation metadata.
func installationRegistryPath(home string) string {
	if os.Getenv("APPDATA") != "" && os.PathSeparator == '\\' {
		return filepath.Join(os.Getenv("APPDATA"), "AgentRelay", "installations.json")
	}
	return filepath.Join(home, ".config", "agent-relay", "installations.json")
}

// readInstallations loads the client map and rejects values unsafe for credential-store identifiers.
func readInstallations(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read installation registry: %w", err)
	}
	return decodeInstallations(data)
}

// decodeInstallations parses and validates a persisted host-local installation map.
func decodeInstallations(data []byte) (map[string]string, error) {
	installations := map[string]string{}
	if err := json.Unmarshal(data, &installations); err != nil {
		return nil, fmt.Errorf("decode installation registry: %w", err)
	}
	for _, id := range installations {
		if err := validateInstallationID(id); err != nil {
			return nil, fmt.Errorf("installation registry contains an invalid credential identifier")
		}
	}
	return installations, nil
}

// LoadToken reads a token only after validating its opaque installation identifier.
func LoadToken(store CredentialStore, installationID string) (string, error) {
	if err := validateInstallationID(installationID); err != nil {
		return "", err
	}
	return store.Get(installationID)
}

// InstallationIDForClient finds a client's stable local MLS and credential-store identity.
func InstallationIDForClient(client relay.AgentClient) (string, error) {
	if !client.Valid() {
		return "", fmt.Errorf("unsupported client %q", client)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	return registeredInstallationID(home, client)
}

// registeredInstallationID returns an error if this host has not enrolled the requested client.
func registeredInstallationID(home string, client relay.AgentClient) (string, error) {
	installations, err := readInstallations(installationRegistryPath(home))
	if err != nil {
		return "", err
	}
	installationID := installations[string(client)]
	if installationID == "" {
		return "", fmt.Errorf("%s is not registered on this host", client)
	}
	return installationID, nil
}

// NewInstallationID creates an opaque identifier suitable for a credential-store account name.
func NewInstallationID() (string, error) {
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate installation ID: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

// validateInstallationID rejects separators that could escape the credential-store namespace.
func validateInstallationID(installationID string) error {
	if installationID == "" || strings.ContainsAny(installationID, " /\\\t\n") {
		return fmt.Errorf("invalid installation ID")
	}
	return nil
}

// trimSlash removes trailing separators before the bridge appends its fixed MCP route.
func trimSlash(value string) string {
	return strings.TrimRight(value, "/")
}

// writeInstallationRegistry stores validated installation metadata with private file permissions.
func writeInstallationRegistry(home string, installations map[string]string) error {
	return writeJSONPrivate(installationRegistryPath(home), installations)
}

// EnrolledInstallations returns the installation ID of every client enrolled
// on this host, keyed by client name.
func EnrolledInstallations() (map[string]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find user home: %w", err)
	}
	return readInstallations(installationRegistryPath(home))
}
