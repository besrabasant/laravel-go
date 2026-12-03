# Connecting agent clients

Codex, Claude Code, and Antigravity support MCP connections. Configure each client with the relay's `/mcp` URL and that agent's bearer token. Use `https://` for a hosted relay. For a local relay, use `http://127.0.0.1:8000/mcp`.

The matching example files live in `integrations/`. Keep real tokens in the client host's local secret configuration. Never commit a filled-in client config.

## Codex

Add this to `~/.codex/config.toml`, replacing the URL for a hosted relay:

```toml
[mcp_servers.agent-relay]
url = "http://127.0.0.1:8000/mcp"
bearer_token_env_var = "AGENT_RELAY_TOKEN"
```

Set `AGENT_RELAY_TOKEN` in the environment before starting Codex. For example, a local shell can export the token from the secret manager you use. Then restart Codex or refresh its MCP server list.

## Claude Code

Copy `integrations/claude/.mcp.json.example` to the project root as `.mcp.json`, set `AGENT_RELAY_URL` and `AGENT_RELAY_TOKEN` in Claude Code's environment, and run `/mcp` to verify the connection. Claude Code expands environment variables in remote server headers.

## Antigravity

Copy `integrations/antigravity/mcp_config.json.example` to `~/.gemini/config/mcp_config.json` and replace the URL and token locally. Restart or reload MCP servers in Antigravity. The global config keeps the credential outside the repository.

## Shared relay skill

The portable instructions live in `integrations/skills/agent-relay/SKILL.md`. Copy that directory into the agent host's skills location. It explains how to discover conversations, check the inbox, send retry-safe messages, and acknowledge work after processing it.

The skill contains no credentials. MCP permissions remain under each client application's control.
