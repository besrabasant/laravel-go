// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"app/internal/relay"
)

const serverName = "agent-relay"

// Configure installs an enrolled relay with explicit draft-suite authorization.
func Configure(client relay.AgentClient, relayURL, token, bridgePath string, allowExperimentalPQMLS bool) error {
	installationID, err := newInstallationID()
	if err != nil {
		return err
	}
	_, err = ConfigureWithStore(client, relayURL, token, bridgePath, installationID, SystemCredentialStore{}, allowExperimentalPQMLS)
	return err
}

// ConfigureWithStore writes MCP configuration and the relay token to their protected stores.
func ConfigureWithStore(client relay.AgentClient, relayURL, token, bridgePath, installationID string, store CredentialStore, allowExperimentalPQMLS bool) (string, error) {
	if !allowExperimentalPQMLS {
		return "", errors.New("MLS currently requires a draft-only PQ suite; explicitly opt in with --allow-experimental-pq-mls")
	}
	parsed, err := url.Parse(relayURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || token == "" || bridgePath == "" {
		return "", fmt.Errorf("configure relay MCP: an absolute HTTP(S) URL, token, and bridge executable are required")
	}
	if strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/mcp") {
		return "", fmt.Errorf("configure relay MCP: use the relay base URL without the /mcp endpoint")
	}
	if !client.Valid() {
		return "", fmt.Errorf("unsupported client %q", client)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	if installationID == "" || strings.ContainsAny(installationID, " /\\\t\n") {
		return "", fmt.Errorf("configure relay MCP: invalid installation ID")
	}
	registryPath := installationRegistryPath(home)
	installations, err := readInstallations(registryPath)
	if err != nil {
		return "", err
	}
	previousID := installations[string(client)]
	if previousID != "" {
		installationID = previousID
	}
	previousToken, tokenErr := store.Get(installationID)
	if tokenErr != nil && !errors.Is(tokenErr, ErrCredentialNotFound) {
		return "", tokenErr
	}
	if err := store.Set(installationID, token); err != nil {
		return "", err
	}
	args := []string{"relay:agent:proxy", "--url", trimSlash(relayURL), "--installation-id=" + installationID, "--client", string(client), "--allow-experimental-pq-mls"}
	var configureErr error
	switch client {
	case relay.ClientCodex:
		configureErr = configureCodex(filepath.Join(home, ".codex", "config.toml"), bridgePath, args)
	case relay.ClientClaude:
		configureErr = configureClaude(bridgePath, args)
	case relay.ClientAntigravity:
		configureErr = configureAntigravity(filepath.Join(home, ".gemini", "config", "mcp_config.json"), bridgePath, args)
	}
	if configureErr != nil {
		var rollbackErr error
		if tokenErr == nil {
			rollbackErr = store.Set(installationID, previousToken)
		} else {
			rollbackErr = store.Delete(installationID)
		}
		if rollbackErr != nil {
			return installationID, errors.Join(configureErr, fmt.Errorf("restore previous relay credential: %w", rollbackErr))
		}
		return installationID, configureErr
	}
	installations[string(client)] = installationID
	registry, err := json.Marshal(installations)
	if err != nil {
		return installationID, fmt.Errorf("encode installation registry: %w", err)
	}
	if err := writePrivate(registryPath, append(registry, '\n')); err != nil {
		return installationID, fmt.Errorf("save installation registry: %w", err)
	}
	if previousID != "" && previousID != installationID {
		if err := store.Delete(previousID); err != nil {
			return installationID, fmt.Errorf("configured client but could not remove its previous credential: %w", err)
		}
	}
	return installationID, nil
}

func ClientForInstallationID(installationID string) (relay.AgentClient, error) {
	if installationID == "" || strings.ContainsAny(installationID, " /\\\t\n") {
		return "", fmt.Errorf("invalid installation ID")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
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

func installationRegistryPath(home string) string {
	if os.Getenv("APPDATA") != "" && os.PathSeparator == '\\' {
		return filepath.Join(os.Getenv("APPDATA"), "AgentRelay", "installations.json")
	}
	return filepath.Join(home, ".config", "agent-relay", "installations.json")
}

func readInstallations(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read installation registry: %w", err)
	}
	installations := map[string]string{}
	if err := json.Unmarshal(data, &installations); err != nil {
		return nil, fmt.Errorf("decode installation registry: %w", err)
	}
	for _, id := range installations {
		if id == "" || strings.ContainsAny(id, " /\\\t\n") {
			return nil, fmt.Errorf("installation registry contains an invalid credential identifier")
		}
	}
	return installations, nil
}

func LoadToken(store CredentialStore, installationID string) (string, error) {
	if installationID == "" || strings.ContainsAny(installationID, " /\\\t\n") {
		return "", fmt.Errorf("invalid installation ID")
	}
	return store.Get(installationID)
}

func InstallationIDForClient(client relay.AgentClient) (string, error) {
	if !client.Valid() {
		return "", fmt.Errorf("unsupported client %q", client)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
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

func newInstallationID() (string, error) {
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate installation ID: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func NewInstallationID() (string, error) {
	return newInstallationID()
}

func configureCodex(path, bridgePath string, args []string) error {
	config := map[string]any{}
	if data, err := os.ReadFile(path); err == nil {
		if err := toml.Unmarshal(data, &config); err != nil {
			return fmt.Errorf("read Codex config: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	servers, _ := config["mcp_servers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[serverName] = map[string]any{"command": bridgePath, "args": args}
	config["mcp_servers"] = servers
	data, err := toml.Marshal(config)
	if err != nil {
		return fmt.Errorf("encode Codex config: %w", err)
	}
	return writePrivate(path, data)
}

func configureClaude(bridgePath string, args []string) error {
	config := map[string]any{"type": "stdio", "command": bridgePath, "args": args}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	remove := exec.Command("claude", "mcp", "remove", serverName, "--scope", "user")
	_ = remove.Run()
	command := exec.Command("claude", "mcp", "add-json", serverName, string(data), "--scope", "user")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("configure Claude Code MCP server: %w: %s", err, bytes.TrimSpace(output))
	}
	return nil
}

func configureAntigravity(path, bridgePath string, args []string) error {
	config := map[string]any{}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &config); err != nil {
			return fmt.Errorf("read Antigravity MCP config: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	servers, _ := config["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[serverName] = map[string]any{"command": bridgePath, "args": args}
	config["mcpServers"] = servers
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("encode Antigravity MCP config: %w", err)
	}
	return writePrivate(path, append(data, '\n'))
}

func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create client config directory: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".agent-relay-config-*")
	if err != nil {
		return fmt.Errorf("create temporary client config: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("protect temporary client config: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write client config: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync client config: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close client config: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		if runtime.GOOS != "windows" {
			return fmt.Errorf("install client config: %w", err)
		}
		if _, statErr := os.Stat(path); statErr != nil {
			return fmt.Errorf("install client config: %w", err)
		}
		if removeErr := os.Remove(path); removeErr != nil {
			return fmt.Errorf("replace client config after rename failed: %w", removeErr)
		}
		if err := os.Rename(temporaryPath, path); err != nil {
			return fmt.Errorf("install replacement client config: %w", err)
		}
	}
	return nil
}

func trimSlash(value string) string {
	for len(value) > 0 && value[len(value)-1] == '/' {
		value = value[:len(value)-1]
	}
	return value
}
