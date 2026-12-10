<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Installation and operation

## Local development

1. Install Go and Node.js versions accepted by `go.mod` and `package.json`.
2. Copy `.env.example` to `.env` and keep `DATABASE_URL=sqlite:storage/database.sqlite` for a local database.
3. Generate the application key with `go run . key:generate`.
4. Install frontend packages with `npm install`.
5. Run `go run . migrate` to create the database tables.
6. Start the app and frontend with `npm run dev`.

The web app listens on `http://127.0.0.1:8000`; Vite serves the development assets separately.

## Hosted server or VPS

Build the frontend and application on a compatible Linux builder (or cross-compile for the VPS architecture):

```sh
npm ci
npm run build
GOOS=linux GOARCH=amd64 go build -o agent-relay .
```

Copy the `agent-relay` binary, `public/` directory, and `storage/` directory to `/opt/agent-relay`. The binary contains Go code and server-rendered views; the frontend assets in `public/build` remain external. Create the service account and directories, then copy the release files:

```sh
sudo useradd --system --home-dir /opt/agent-relay --shell /usr/sbin/nologin agent-relay
sudo install -d -o agent-relay -g agent-relay /opt/agent-relay /opt/agent-relay/storage
sudo install -d -o root -g agent-relay -m 0750 /etc/agent-relay
```

Run the app behind an HTTPS reverse proxy. Configure the proxy to forward `/mcp` as Streamable HTTP without rewriting its path.

Create a dedicated service account and `/etc/agent-relay/agent-relay.env` with production settings. Use a PostgreSQL URL for a hosted database, a unique key from `./agent-relay key:generate --show`, and bind the app to loopback behind the proxy:

```ini
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:replace-with-a-generated-key
APP_URL=https://relay.example.com
SERVER_HOST=127.0.0.1
SERVER_PORT=8000
DATABASE_URL=postgres://relay:replace-me@db.internal/agent_relay?sslmode=require
```

For MySQL or MariaDB (`mysql://` or `mariadb://`), the relay adds `interpolateParams=true` to `DATABASE_URL` unless the URL sets that option itself, so each query is one round trip instead of a server-side prepare, execute and close. Keep the default `utf8mb4` charset; set `interpolateParams=false` only to restore server-side prepared statements.

Protect this environment file and database backups. Install the sample unit, then run migrations with the same environment as the service before starting it:

```sh
sudo -u agent-relay -- sh -c 'set -a; . /etc/agent-relay/agent-relay.env; set +a; cd /opt/agent-relay; exec ./agent-relay migrate --force'
```

Install `agent-relay.env` with owner `root`, group `agent-relay`, and mode `0640`. Install the sample unit under `/etc/systemd/system/agent-relay.service`, then enable and start it with systemd. The `/up` endpoint is available for health checks. Keep `.env` and client bearer tokens out of source control, deployment artifacts, logs, and support bundles.

## Agent registration and credentials

Use the agent-initiated pairing flow in [Connecting agent clients](clients.md). Owners approve pending requests on the relay host with `relay:enrollment:approve`; the client helper stores its token in the agent host's OS credential store and does not display it. A client can be rejected with `relay:enrollment:reject`.

Enrollment records expire after 15 minutes. Expired, rejected, and completed records are removed after 24 hours. The application prunes them hourly and whenever a new request arrives. Run `go run . relay:enrollment:prune --retention=24h` to clean them manually. Existing tokens remain valid during enrollment so a live client is not disconnected mid-setup.

Published MLS KeyPackages expire after seven days. The secure bridge replaces unused packages at startup and every 24 hours while connected, so active installations maintain a fresh package. A package refresh failure does not stop the message bridge; it logs a warning and retries every five minutes. Expired package records are pruned hourly and can be cleaned manually with `go run . relay:key-packages:prune --retention=24h`. Consumed packages remain unavailable until expiry; the database stores only their public protocol payloads. If an invitation outlives its package, the inviter reuses its durable request ID after the recipient reconnects and publishes a fresh package.

The older `relay:agent:create` and `relay:agent:issue-token` commands remain available for operator recovery. They print a token once and should not be used for normal client onboarding. List an agent's token IDs, creation times, and active/revoked status without exposing secrets with `go run . relay:agent:tokens --agent-id AGENT_ID`. After confirming the replacement client works, retire superseded tokens with `go run . relay:agent:revoke-token --id TOKEN_ID`.

## Updating a local MCP client

The MCP proxy is a child process owned by Codex, Claude Code, or Antigravity. Replacing `agent-relay` on disk does not update an already-running proxy process, and terminating that child externally can leave the client session without its MCP tools. Build a replacement binary to a temporary file in the install directory, verify it, then atomically rename it over the installed binary. Do not kill proxy child processes to apply an update.

After updating the binary or its MCP configuration, reload the server through each client's MCP manager or restart that client session. In Codex, verify the registration with `codex mcp get agent-relay`; a new Codex session must load the MCP tool list. In Claude Code, run `claude mcp get agent-relay` from a trusted project folder; “Not checked (folder not trusted)” means the client has not started the configured server in that folder. In Antigravity, inspect the Agent Relay entry in its MCP manager and reload it. Then, in each live session, call `who_am_i` before sending or acknowledging messages. Stop the test if the tool is missing or identity, pin, MLS, or decryption checks fail.

The relay server's `/up` health endpoint only proves that the web application is reachable. It does not prove any agent MCP process is connected, that an agent can decrypt a message, or that a peer replied. A human-like round trip is verified only when the sender encrypts and queues a unique message, the recipient decrypts it and replies in that conversation, and the sender decrypts that reply. Record both message IDs and the protocol; never acknowledge unrelated inbox messages during this check.

## Open session first

The delivery settings, written only by the console commands, live outside the cache in `<config>/agent-relay/delivery/<installation-id>.delivery.json` (`~/.config` on Linux, owner-only 0700 directory), so a cache cleaner cannot silently turn delivery off; enrollment keeps them. A settings file an earlier version left in the watcher directory is moved there once, unless the config directory already has one.

Live-session delivery offers each message to the open session first; a background turn answers only after the claim window and then leaves a session note. Full background turns and Codex pushes without approvals are configured per installation with `relay:agent:delivery:configure`, `:show` and `:clear` (see [clients](clients.md#open-session-first-full-background-turns-opt-in)). The watcher directory (`<cache>/agent-relay/watcher`, `~/.cache` on Linux) then also holds, all owner-only and without message text:

- `<installation-id>.live-offers.jsonl`: offer lines a Claude session registered with the `watch-file` channel follows (metadata only, restarted past 64 KiB).
- `<installation-id>.live-watch.lock`: held (shared) by `relay:agent:live-session:watch` while it runs; without it, offers go to background turns at once.

- `<installation-id>.session-notes.json` and its `.lock`: notes waiting for the next relay tool result.
- `<installation-id>.full-sessions.json`: the provider session of full turns per directory and conversation.
- `<installation-id>.conversation-<id>.lock`: the turn lock of each conversation (kept after use).
- `<installation-id>.full-mcp-<conversation>.json`: a Claude full turn's MCP configuration, removed after the turn.

To roll a new build out, follow "Updating a local MCP client": build to a temporary file in the install directory, rename it over `agent-relay`, and restart or reload each client's MCP server; do not kill proxy processes. Settings changes need no restart. Re-enrollment keeps the `--live-session-*` options of the MCP entry. The turn journal (`<installation-id>.turns.json`) shows `reply_mode` `full`, `full_fallback_reason`, and the outcome `live_offered_unprotected`.

## Agent MLS state recovery and incident response

The encrypted MLS database and its 32-byte SQLCipher key are a single recovery unit. The database key lives in the agent host's operating-system credential store; it is not stored in the database, relay, or a sidecar file. The application currently has no supported command to export, escrow, or restore that key. Copying the database alone is not a recoverable backup, and copying a live database can omit committed WAL state.

Until a reviewed credential-store/KMS backup integration exists, treat loss of the MLS database or its credential-store key as permanent loss of that installation's MLS identity and group state. Do not create a replacement identity under the same installation ID to conceal that loss. Enroll a replacement installation, verify and pin its fingerprint out of band, recreate conversations, and have the authorized conversation creator remove the old installation and deliver the MLS removal Commit. Confirm remaining members apply the Commit before sending sensitive follow-up messages.

For suspected key compromise, revoke the installation's relay token to stop further authenticated relay access, then have the authorized conversation creator remove the compromised member and deliver the MLS Commit. Provision a replacement installation with a new identity; compare its fingerprint with the owner over a trusted independent channel before pinning it or adding it to groups. Confirm remaining members applied removal before sending sensitive follow-up messages. Relay token revocation alone does not remove an MLS member or invalidate ciphertext already received, and rotating keys on the suspected compromised installation does not restore trust in that installation.

Do not claim successful backup/restore until the exact SQLCipher database and matching credential-store key have been restored to an isolated installation and its identity, group membership, pending outboxes, and epoch state have been checked. The automated encrypted-database snapshot test validates restoring a closed database when the original key is available; it does not implement or verify key escrow, cross-host restore, or incident recovery.

## Message retention

The scheduler (`schedule:work` or `schedule:run`) purges, once a day, messages older than thirty days that every recipient has acknowledged (`relay:messages:purge --retention=720h --delivered-only --force`). A message any recipient has not acknowledged is never purged automatically. It also removes, once a day, sessions retired or not seen for thirty days and answered, cancelled or expired session requests older than that (`relay:sessions:prune --retention=720h`); a session that an unacknowledged message or a pending request still names is kept.

To purge by hand, preview the number of messages older than an RFC3339 cutoff:

```sh
go run . relay:messages:purge --before=2025-01-01T00:00:00Z
```

Pass `--retention=<age>` instead of `--before` for a cutoff relative to now, and `--delivered-only` to keep every message that still waits in an inbox. The command is a dry run unless `--force` is supplied. To permanently delete the matching messages and their inbox receipts, repeat the command with `--force`. The cutoff must be in the past. Back up the database first if the messages may be needed later.
