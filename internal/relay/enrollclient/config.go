// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package enrollclient manages host-local credentials, MLS state paths, and agent MCP setup.
package enrollclient

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"app/internal/relay"
)

// serverName is the stable MCP entry installed for enrolled clients.
const serverName = "agent-relay"

// clientConfiguration carries one client's validated setup and rollback state.
type clientConfiguration struct {
	client            relay.AgentClient // Client whose local MCP configuration is being installed.
	relayURL          string            // Normalized relay base URL, without the MCP endpoint.
	token             string            // Newly issued bearer token stored outside MCP configuration.
	bridgePath        string            // Absolute path to the local stdio bridge executable.
	installationID    string            // Stable local MLS and credential-store identity.
	previousID        string            // Prior registry value retained until replacement is complete.
	previousToken     string            // Existing credential restored if MCP configuration fails.
	previousTokenUsed bool              // Distinguishes a missing credential from an empty stored value.
	store             CredentialStore   // Protected storage adapter for relay bearer tokens.
	installations     map[string]string // Host-local mapping from client kind to stable installation ID.
	home              string            // Home directory used to resolve client and registry settings.
}

// Configure installs an enrolled relay with explicit draft-suite authorization.
func Configure(client relay.AgentClient, relayURL, token, bridgePath string, allowExperimentalPQMLS bool) error {
	installationID, err := NewInstallationID()
	if err != nil {
		return err
	}
	_, err = ConfigureWithStore(client, relayURL, token, bridgePath, installationID, SystemCredentialStore{}, allowExperimentalPQMLS)
	return err
}

// ConfigureWithStore writes MCP configuration and the relay token to protected stores.
func ConfigureWithStore(client relay.AgentClient, relayURL, token, bridgePath, installationID string, store CredentialStore, allowExperimentalPQMLS bool) (string, error) {
	if !allowExperimentalPQMLS {
		return "", errors.New("MLS currently requires a draft-only PQ suite; explicitly opt in with --allow-experimental-pq-mls")
	}
	if err := validateClientConfiguration(client, relayURL, token, bridgePath, installationID); err != nil {
		return "", err
	}
	configuration, err := prepareClientConfiguration(client, relayURL, token, bridgePath, installationID, store)
	if err != nil {
		return "", err
	}
	return applyClientConfiguration(configuration)
}

// validateClientConfiguration rejects invalid or ambiguous MCP setup before writing credentials.
func validateClientConfiguration(client relay.AgentClient, relayURL, token, bridgePath, installationID string) error {
	if !validRelayConfigurationURL(relayURL) || token == "" || bridgePath == "" {
		return fmt.Errorf("configure relay MCP: an absolute HTTP(S) URL, token, and bridge executable are required")
	}
	if hasMCPPath(relayURL) {
		return fmt.Errorf("configure relay MCP: use the relay base URL without the /mcp endpoint")
	}
	if !client.Valid() {
		return fmt.Errorf("unsupported client %q", client)
	}
	return validateInstallationID(installationID)
}

// validRelayConfigurationURL reports whether a relay address has an absolute HTTP(S) origin.
func validRelayConfigurationURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == ""
}

// hasMCPPath rejects URLs that would duplicate the bridge's fixed MCP endpoint.
func hasMCPPath(value string) bool {
	parsed, _ := url.Parse(value)
	return strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/mcp")
}

// prepareClientConfiguration resolves the stable installation and prior credential.
func prepareClientConfiguration(client relay.AgentClient, relayURL, token, bridgePath, installationID string, store CredentialStore) (clientConfiguration, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return clientConfiguration{}, fmt.Errorf("find user home: %w", err)
	}
	installations, err := readInstallations(installationRegistryPath(home))
	if err != nil {
		return clientConfiguration{}, err
	}
	return configurationWithPreviousCredential(client, relayURL, token, bridgePath, installationID, store, home, installations)
}

// configurationWithPreviousCredential retains the existing MLS installation identity on re-enrollment.
func configurationWithPreviousCredential(client relay.AgentClient, relayURL, token, bridgePath, installationID string, store CredentialStore, home string, installations map[string]string) (clientConfiguration, error) {
	previousID := installations[string(client)]
	if previousID != "" {
		installationID = previousID
	}
	previousToken, previousTokenUsed, err := previousCredential(store, installationID)
	if err != nil {
		return clientConfiguration{}, err
	}
	return clientConfiguration{client: client, relayURL: trimSlash(relayURL), token: token, bridgePath: bridgePath, installationID: installationID, previousID: previousID, previousToken: previousToken, previousTokenUsed: previousTokenUsed, store: store, installations: installations, home: home}, nil
}

// previousCredential returns an existing token while treating absence as a first enrollment.
func previousCredential(store CredentialStore, installationID string) (string, bool, error) {
	token, err := store.Get(installationID)
	if err != nil && !errors.Is(err, ErrCredentialNotFound) {
		return "", false, err
	}
	return token, err == nil, nil
}

// applyClientConfiguration writes credentials, client config, and the local installation registry.
func applyClientConfiguration(configuration clientConfiguration) (string, error) {
	if err := configuration.store.Set(configuration.installationID, configuration.token); err != nil {
		return "", err
	}
	if err := configureMCPClient(configuration); err != nil {
		return configuration.installationID, rollbackClientConfiguration(configuration, err)
	}
	if err := persistClientInstallation(configuration); err != nil {
		return configuration.installationID, err
	}
	return configuration.installationID, retirePreviousCredential(configuration)
}

// configureMCPClient writes the local MCP server entry for the selected
// agent application, keeping the live-session options of the current entry.
func configureMCPClient(configuration clientConfiguration) error {
	args := append(bridgeArguments(configuration), preservedLiveSessionOptions(configuration)...)
	switch configuration.client {
	case relay.ClientCodex:
		return configureCodex(codexConfigurationPath(configuration.home), configuration.bridgePath, args)
	case relay.ClientClaude:
		return configureClaude(configuration.bridgePath, args)
	case relay.ClientAntigravity:
		return configureAntigravity(antigravityConfigurationPath(configuration.home), configuration.bridgePath, args)
	default:
		return fmt.Errorf("unsupported client %q", configuration.client)
	}
}

// rollbackClientConfiguration restores the credential and preserves the configuration failure.
func rollbackClientConfiguration(configuration clientConfiguration, cause error) error {
	if configuration.previousTokenUsed {
		if err := configuration.store.Set(configuration.installationID, configuration.previousToken); err != nil {
			return errors.Join(cause, fmt.Errorf("restore previous relay credential: %w", err))
		}
		return cause
	}
	if err := configuration.store.Delete(configuration.installationID); err != nil {
		return errors.Join(cause, fmt.Errorf("remove new relay credential: %w", err))
	}
	return cause
}

// persistClientInstallation atomically updates this host's client-to-installation index.
func persistClientInstallation(configuration clientConfiguration) error {
	configuration.installations[string(configuration.client)] = configuration.installationID
	return writeInstallationRegistry(configuration.home, configuration.installations)
}

// retirePreviousCredential removes a superseded token after the replacement is configured.
func retirePreviousCredential(configuration clientConfiguration) error {
	if configuration.previousID != "" && configuration.previousID != configuration.installationID {
		return configuration.store.Delete(configuration.previousID)
	}
	return nil
}
