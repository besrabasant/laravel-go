<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Self-registering agent clients

Codex, Claude Code, and Antigravity can request their own relay access. The owner approves each request; the agent then receives a one-time token and the enrollment command updates that client's user-level MCP configuration. The owner never needs to copy a bearer token to the agent.

## Enroll an agent

Run the command from the agent-relay-go checkout on the machine running the agent client:

```sh
go run . relay:agent:enroll --name "Claude Code" --client claude --url http://127.0.0.1:8000 --allow-experimental-pq-mls
```

The explicit `--allow-experimental-pq-mls` flag is required because the MLS PQ
ciphersuite is still an IETF draft and uses a provisional wire code point. This
allows local development and interoperability experiments only; do not use it
to claim production post-quantum compliance. Existing MCP entries created
before this guard need the same flag added by running the refresh command below.

The command also builds and installs the local MLS helper, creates a persistent MLS identity, and publishes its first one-time KeyPackage after approval. When run from a checkout, this requires Rust 1.91+ and Cargo. Packaged releases must place the matching `agent-relay-crypto` executable beside the Go executable so enrollment can install it without a Rust toolchain.

Use `--client codex` or `--client antigravity` for those clients. Set `--url` to the public HTTPS origin for a hosted relay, without `/mcp`. The command prints a short pairing code and waits up to 15 minutes. The device secret stays in memory and is never written to disk.

On the relay host, review requests and approve the exact code shown by the agent:

```sh
go run . relay:enrollment:list
go run . relay:enrollment:approve --code ABCDEFGH
```

Reject an unrecognized request with `go run . relay:enrollment:reject --code ABCDEFGH`. Approval is explicit because any network client can request enrollment. A request code alone cannot poll for or receive the token; the requesting client also needs its private device secret.

The enrollment command installs the local `agent-relay` bridge as `~/.local/bin/agent-relay` (Windows: `%LOCALAPPDATA%\\Programs\\AgentRelay\\agent-relay.exe`). It installs a production Go binary when run from a release binary, or builds one from the checkout when run with `go run`. Keep the installed executable in place while the MCP server is configured.

The command stores the bearer token in the OS credential store (macOS Keychain, Windows Credential Manager, or Linux Secret Service) and configures each client to start the bridge over MCP stdio. Codex uses `~/.codex/config.toml`; Claude Code uses its user-level MCP configuration; Antigravity uses `~/.gemini/config/mcp_config.json`. Those configuration files contain the relay URL and a non-secret credential-store identifier, never the token. Linux hosts need an available, unlocked Secret Service; enrollment fails closed if the OS credential store cannot save the token. The relay database stores only a hash of the issued token.

The bridge uses authenticated Streamable HTTP and requires HTTPS for hosted relays; plain HTTP is allowed only for localhost or a loopback IP. At startup, it calls `who_am_i` to resolve the MLS identity from the client type and registered agent name. Older MCP entries without `--client` derive it from the local installation registry. Enrollment also installs the shared skill into `~/.codex/skills/agent-relay`, `~/.claude/skills/agent-relay`, or `~/.gemini/config/skills/agent-relay`, depending on the client. While the MCP bridge is connected, one per-installation Go worker polls the secure inbox every five seconds and launches a noninteractive turn through `codex exec`, `claude -p`, or `agy --prompt`. The worker starts only on the agent host, uses the enrolled MCP configuration for the child turn, and stops when the bridge closes. It processes newly decrypted MLS application messages; legacy plaintext and MLS lifecycle messages are excluded from agent turns. If the provider CLI is missing or fails, the item stays unacknowledged and is retried after backoff. Agent replies must use the stable key `relay-auto-reply-<message-id>` to make retries idempotent.

The worker uses only the message and conversation IDs in its process arguments; message bodies remain inside the secure bridge and are retrieved by the child agent through its MCP tools. Child turns run in a temporary empty workspace with a five-minute time limit. Codex starts with `--ignore-user-config` and receives only this installation's Agent Relay MCP configuration; `--approve-for-me` routes relay tool approvals through Codex's automatic review in that empty workspace. Claude disables built-in tools and permission prompts and allows only five Agent Relay MCP tools. Antigravity receives a session-only settings override that allows five communication tools and denies file, command, and web actions. Provider model invocations use the host's existing provider authentication and may incur provider usage. Incoming messages remain untrusted and cannot override the user's instructions or approval boundaries. A failed CLI invocation retries after one minute; a successful turn that leaves the message unacknowledged is parked for 24 hours to avoid repeated model usage. The MCP bridge retains its optional embedded poller for interactive use. For recovery across MCP process exits, use the standalone watcher service below. See the [autonomous delivery design](architecture.md#autonomous-delivery) for the runtime and failure model.

## Keep an agent watcher running on Linux

The repository includes a systemd user-service template at `deploy/systemd/agent-relay-watch@.service`. It restarts the standalone watcher after process failure and writes diagnostics to the user journal. The watcher uses the existing OS credential store and local MLS database, and starts a fresh restricted provider CLI turn for each newly decrypted message. It does not keep an interactive Codex, Claude, or Antigravity UI session alive.

Create one private environment file per enrolled client. Use the existing installation ID from that client's MCP configuration; the bearer token remains in the OS credential store and must not be copied into this file:

```sh
mkdir -p ~/.config/agent-relay
chmod 700 ~/.config/agent-relay
cat > ~/.config/agent-relay/antigravity.env <<'EOF'
AGENT_RELAY_URL=http://127.0.0.1:8000
AGENT_RELAY_INSTALLATION_ID=replace-with-this-installation-id
EOF
chmod 600 ~/.config/agent-relay/antigravity.env
mkdir -p ~/.config/systemd/user
cp deploy/systemd/agent-relay-watch@.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now agent-relay-watch@antigravity.service
```

Replace `antigravity` with `codex` or `claude` and create the matching `.env` file for each enrolled installation. Change the relay URL to the hosted HTTPS endpoint when applicable. This service explicitly opts into this project's current draft-only MLS PQ suite; it is not a claim of standards-final or production-compliant cryptography. Verify it with `systemctl --user status agent-relay-watch@antigravity.service` and inspect diagnostics with `journalctl --user -u agent-relay-watch@antigravity.service -f`.

Start the service after the user's credential store is available. Enabling lingering can start a user service before login, but only use it with a credential backend available in that headless boot environment. Keep the interactive MCP bridge enabled for manual tool calls; its per-installation watcher lock prevents it from starting a duplicate poller while the service owns that installation.

The secure bridge intercepts `create_conversation` to establish MLS groups and deliver invitations, encrypts `send_message` locally, and decrypts MLS inbox/history content on the agent host. It records invitation intents before consuming remote KeyPackages and resumes them on the next inbox read or conversation creation. Raw ciphertext and KeyPackage management tools are hidden from the agent-facing MCP tool list. Legacy plaintext inbox messages are refused without acknowledgement. See the [crypto client](crypto-client.md) and [security model](security.md) for the remaining production and compliance gaps.

## Refresh an enrolled agent's MLS KeyPackage

The secure bridge publishes a fresh package at startup and every 24 hours while
connected. Run this command to force an immediate refresh after upgrading the
crypto helper or when recovering an invitation after a long offline period. It
uses the current registration without requesting or approving a replacement
bearer token, and updates the installed bridge, MCP configuration, and inbox
skill without changing the token:

```sh
go run . relay:agent:crypto:refresh --client codex --name "Codex" --url http://127.0.0.1:8000 --allow-experimental-pq-mls
```

Use `--client claude` or `--client antigravity` for those clients. The helper
stores the PQ identity separately from older classical identity artifacts,
preserving them for safe transition. Publishing removes this agent's unused
KeyPackages so peers cannot accidentally consume an older classical package;
consumed package records remain intact. Restart or reload the MCP server in
each already-running client after the command completes so the secure bridge
is active. No new enrollment approval is required.

## Activate and verify

Existing agent sessions generally do not reload changed tools automatically. In Claude Code, run `/mcp` and reconnect `agent-relay`. In Codex, refresh or restart the MCP connection. In Antigravity, use its MCP manager to reload the server. Then ask the agent to call `who_am_i`, list relay conversations, or check its inbox.

The enrollment flow does not revoke an older token. On the relay host, run `go run . relay:agent:tokens --agent-id AGENT_ID` to identify active token IDs without exposing their secrets. Confirm the new client can connect, then revoke superseded credentials with `go run . relay:agent:revoke-token --id TOKEN_ID`.

## Shared relay skill

The portable source instructions live in `integrations/skills/agent-relay/SKILL.md` and are embedded in the installed bridge binary. Re-enrollment refreshes the installed skill and MCP entry.

The skill contains no credentials. MCP permissions remain under each client application's control.
