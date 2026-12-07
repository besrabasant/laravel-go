// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

// RelayAgentCryptoRefresh republishes an enrolled agent's MLS KeyPackage.
type RelayAgentCryptoRefresh struct {
	client                 string // Client application whose host-local identity is refreshed.
	name                   string // Agent name bound to the signing identity's MLS credential.
	relayURL               string // Relay base URL used for KeyPackage publication.
	allowExperimentalPQMLS bool   // Explicit acknowledgement for the current draft-only suite.
	source                 string // Agent Relay checkout to build the helper and bridge from; see sourceFlagUsage.
}

// Name returns the command name for refreshing the local MLS KeyPackage.
func (*RelayAgentCryptoRefresh) Name() string { return "relay:agent:crypto:refresh" }

// Description explains that refresh still uses the experimental draft suite.
func (*RelayAgentCryptoRefresh) Description() string {
	return "Publish a KeyPackage using the experimental draft MLS PQ suite"
}

// Flags defines client identity, relay address, and draft-suite acknowledgement options.
func (command *RelayAgentCryptoRefresh) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.client, "client", "", "Enrolled client: codex, claude, or antigravity")
	flags.StringVar(&command.name, "name", "", "Agent name used in its MLS identity")
	flags.StringVar(&command.relayURL, "url", "http://127.0.0.1:8000", "Relay base URL")
	flags.BoolVar(&command.allowExperimentalPQMLS, "allow-experimental-pq-mls", false, "Opt in to the draft-only MLS PQ suite; not production compliant")
	flags.StringVar(&command.source, "source", "", sourceFlagUsage)
}

// Run republishes local public MLS material and updates the enrolled client's bridge configuration.
func (command *RelayAgentCryptoRefresh) Run(ctx context.Context, c *console.Console) error {
	return refreshAgentCrypto(ctx, c, command)
}

// cryptoRefreshRuntime holds validated enrollment settings and local executable paths.
type cryptoRefreshRuntime struct {
	client        relay.AgentClient // Enrolled client kind used to resolve host-local credentials.
	name          string            // Agent name embedded in the local MLS identity.
	baseURL       string            // Validated relay origin without the MCP route.
	installation  string            // Stable identity used by MLS storage and the OS credential store.
	token         string            // Bearer token read from the protected host credential store.
	helperPath    string            // Installed MLS helper executable.
	bridgePath    string            // Updated MCP stdio bridge executable.
	sourceNotice  string            // Why a found checkout was not built from; empty otherwise.
	allowDraftMLS bool              // Explicit owner acknowledgement for draft-suite operation.
}

// refreshAgentCrypto validates configuration before it changes local MLS or relay state.
func refreshAgentCrypto(ctx context.Context, c *console.Console, command *RelayAgentCryptoRefresh) error {
	runtime, err := prepareCryptoRefresh(ctx, command)
	if err != nil {
		return err
	}
	showSourceNotice(c, runtime.sourceNotice)
	identity, err := initializeAgentMLS(ctx, runtime.helperPath, runtime.installation, string(runtime.client)+":"+runtime.name)
	if err != nil {
		return fmt.Errorf("initialize post-quantum MLS identity: %w", err)
	}
	return publishRefreshedKeyPackage(ctx, c, runtime, identity)
}

// prepareCryptoRefresh resolves the enrolled credential and installs the local helper pair.
func prepareCryptoRefresh(ctx context.Context, command *RelayAgentCryptoRefresh) (cryptoRefreshRuntime, error) {
	if !command.allowExperimentalPQMLS {
		return cryptoRefreshRuntime{}, errors.New("MLS currently requires a draft-only PQ suite; pass --allow-experimental-pq-mls only for non-production use")
	}
	if command.name == "" {
		return cryptoRefreshRuntime{}, errors.New("--name is required")
	}
	return resolveCryptoRefresh(ctx, command)
}

// resolveCryptoRefresh loads the stable installation, secret token, and refreshed executables.
func resolveCryptoRefresh(ctx context.Context, command *RelayAgentCryptoRefresh) (cryptoRefreshRuntime, error) {
	client, err := relay.ParseAgentClient(command.client)
	if err != nil {
		return cryptoRefreshRuntime{}, err
	}
	baseURL, err := enrollmentBaseURL(command.relayURL)
	if err != nil {
		return cryptoRefreshRuntime{}, err
	}
	return loadCryptoRefreshCredential(ctx, client, command, baseURL)
}

// loadCryptoRefreshCredential reads the local token and installs both files beside each other.
func loadCryptoRefreshCredential(ctx context.Context, client relay.AgentClient, command *RelayAgentCryptoRefresh, baseURL string) (cryptoRefreshRuntime, error) {
	installation, err := enrollclient.InstallationIDForClient(client)
	if err != nil {
		return cryptoRefreshRuntime{}, err
	}
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installation)
	if err != nil {
		return cryptoRefreshRuntime{}, err
	}
	runtime := cryptoRefreshRuntime{client: client, name: command.name, baseURL: baseURL, installation: installation, token: token, allowDraftMLS: true}
	return installCryptoRefreshExecutables(ctx, runtime, command.source)
}

// installCryptoRefreshExecutables updates the helper and bridge without modifying relay state.
// explicitSource is the --source value; see installAgentExecutables.
func installCryptoRefreshExecutables(ctx context.Context, runtime cryptoRefreshRuntime, explicitSource string) (cryptoRefreshRuntime, error) {
	executables, err := installAgentExecutables(ctx, explicitSource)
	runtime.helperPath, runtime.bridgePath, runtime.sourceNotice = executables.helperPath, executables.bridgePath, executables.notice
	return runtime, err
}

// publishRefreshedKeyPackage sends the newly signed package before replacing the local MCP entry.
func publishRefreshedKeyPackage(ctx context.Context, c *console.Console, runtime cryptoRefreshRuntime, identity mlsKeyPackageResult) error {
	if err := mcpproxy.ReplaceKeyPackage(ctx, runtime.baseURL, runtime.token, identity.keyPackage); err != nil {
		return err
	}
	return configureRefreshedBridge(c, runtime, identity)
}

// configureRefreshedBridge persists explicit draft opt-in and refreshes the installed agent skill.
func configureRefreshedBridge(c *console.Console, runtime cryptoRefreshRuntime, identity mlsKeyPackageResult) error {
	if _, err := enrollclient.ConfigureWithStore(runtime.client, runtime.baseURL, runtime.token, runtime.bridgePath, runtime.installation, enrollclient.SystemCredentialStore{}, runtime.allowDraftMLS); err != nil {
		return fmt.Errorf("update secure agent MCP configuration: %w", err)
	}
	if err := enrollclient.InstallSkill(runtime.client); err != nil {
		return fmt.Errorf("update agent inbox instructions: %w", err)
	}
	showCryptoRefreshComplete(c, runtime.client, identity)
	return nil
}

// showCryptoRefreshComplete tells the operator to reload and provides the fingerprint for peer verification.
func showCryptoRefreshComplete(c *console.Console, client relay.AgentClient, identity mlsKeyPackageResult) {
	c.Successf("Published an experimental draft-suite MLS KeyPackage for %s.", client)
	c.Line("Warning: this suite is not standards-final or production-compliant.")
	c.Line("Updated the local bridge and MCP configuration. Reload the MCP server in the running agent session.")
	c.Linef("MLS identity fingerprint: %s", identity.fingerprint)
}
