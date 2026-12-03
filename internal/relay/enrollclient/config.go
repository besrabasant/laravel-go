package enrollclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

const serverName = "agent-relay"

func Configure(client, relayURL, token string) error {
	parsed, err := url.Parse(relayURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || token == "" {
		return fmt.Errorf("configure relay MCP: an absolute HTTP(S) URL and token are required")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find user home: %w", err)
	}
	endpoint := trimSlash(relayURL) + "/mcp"
	switch client {
	case "codex":
		return configureCodex(filepath.Join(home, ".codex", "config.toml"), endpoint, token)
	case "claude":
		return configureClaude(endpoint, token)
	case "antigravity":
		return configureAntigravity(filepath.Join(home, ".gemini", "config", "mcp_config.json"), endpoint, token)
	default:
		return fmt.Errorf("unsupported client %q", client)
	}
}

func configureCodex(path, endpoint, token string) error {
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
	servers[serverName] = map[string]any{
		"url":          endpoint,
		"http_headers": map[string]string{"Authorization": "Bearer " + token},
	}
	config["mcp_servers"] = servers
	data, err := toml.Marshal(config)
	if err != nil {
		return fmt.Errorf("encode Codex config: %w", err)
	}
	return writePrivate(path, data)
}

func configureClaude(endpoint, token string) error {
	config := map[string]any{
		"type": "http", "url": endpoint,
		"headers": map[string]string{"Authorization": "Bearer " + token},
	}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	command := exec.Command("claude", "mcp", "add-json", serverName, "--scope", "user", "-")
	command.Stdin = bytes.NewReader(data)
	if output, err := command.CombinedOutput(); err != nil {
		redacted := bytes.ReplaceAll(bytes.TrimSpace(output), []byte(token), []byte("[redacted]"))
		return fmt.Errorf("configure Claude Code MCP server: %w: %s", err, redacted)
	}
	return nil
}

func configureAntigravity(path, endpoint, token string) error {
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
	servers[serverName] = map[string]any{
		"serverUrl": endpoint,
		"headers":   map[string]string{"Authorization": "Bearer " + token},
	}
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
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write client config: %w", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("protect client config: %w", err)
	}
	return nil
}

func trimSlash(value string) string {
	for len(value) > 0 && value[len(value)-1] == '/' {
		value = value[:len(value)-1]
	}
	return value
}
