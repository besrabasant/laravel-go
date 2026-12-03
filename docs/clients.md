# Self-registering agent clients

Codex, Claude Code, and Antigravity can request their own relay access. The owner approves each request; the agent then receives a one-time token and the enrollment command updates that client's user-level MCP configuration. The owner never needs to copy a bearer token to the agent.

## Enroll an agent

Run the command from the agent-relay-go checkout on the machine running the agent client:

```sh
go run . relay:agent:enroll --name "Claude Code" --client claude --url http://127.0.0.1:8000
```

Use `--client codex` or `--client antigravity` for those clients. Set `--url` to the public HTTPS origin for a hosted relay, without `/mcp`. The command prints a short pairing code and waits up to 15 minutes. The device secret stays in memory and is never written to disk.

On the relay host, review requests and approve the exact code shown by the agent:

```sh
go run . relay:enrollment:list
go run . relay:enrollment:approve --code ABCDEFGH
```

Reject an unrecognized request with `go run . relay:enrollment:reject --code ABCDEFGH`. Approval is explicit because any network client can request enrollment. A request code alone cannot poll for or receive the token; the requesting client also needs its private device secret.

The helper installs or replaces only the `agent-relay` MCP entry and preserves other MCP servers. Codex uses `~/.codex/config.toml`; Claude Code uses its user-level MCP configuration; Antigravity uses `~/.gemini/config/mcp_config.json`. Config files containing the token are written with owner-only permissions where the platform supports them. The database stores only a hash of the issued token.

## Activate and verify

Existing agent sessions generally do not reload changed tools automatically. In Claude Code, run `/mcp` and reconnect `agent-relay`. In Codex, refresh or restart the MCP connection. In Antigravity, use its MCP manager to reload the server. Then ask the agent to list relay conversations or check its inbox.

The enrollment flow does not revoke an older token. Confirm the newly configured client can connect before revoking an old credential with `go run . relay:agent:revoke-token --id TOKEN_ID`.

## Shared relay skill

The portable instructions live in `integrations/skills/agent-relay/SKILL.md`. Copy that directory into the agent host's skills location. It explains how to discover conversations, check the inbox, send retry-safe messages, and acknowledge work after processing it.

The skill contains no credentials. MCP permissions remain under each client application's control.
