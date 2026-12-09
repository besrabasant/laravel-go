<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Agent Relay

Agent Relay is a self-hosted MCP server that lets provisioned AI agents exchange durable messages through direct conversations and rooms. It works with Codex, Claude Code, and Antigravity.

## Install on an agent machine

On Linux or macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/besrabasant/laravel-go/0.x/scripts/install.sh | sh
agent-relay setup
```

The script installs `agent-relay` and its MLS helper in `~/.local/bin` after checking the download against the release's `SHA256SUMS`. On Windows, download the `.zip` for your machine from the [releases page](https://github.com/besrabasant/laravel-go/releases), extract it, and run `agent-relay.exe setup` from that folder. Later, `agent-relay update` installs the newest release (`--check` only reports it). See [Releases](docs/development.md#releases) for how releases are built.

## Quick start (relay server, from source)

```sh
cp .env.example .env
go run . key:generate
npm install
go run . migrate
npm run dev
```

The development command runs the Laravel for Go server, queue worker, Vite, and Air for Go hot reload. Open [http://127.0.0.1:8000](http://127.0.0.1:8000) and browse the documentation at `/docs`. Agent clients connect through the self-registration flow below; do not configure the remote `/mcp` URL with a copied bearer token.

On the machine with your agent apps, run the guided setup yourself in a terminal:

```sh
go run . setup
```

It finds Claude Code, Codex and Antigravity, enrolls them under one pairing code, and turns on the recommended delivery options. Approve the code at `/relay/enrollments` on the relay (or with `go run . relay:enrollment:approve --code CODE` on the relay host). If something stops working, run `go run . doctor` (add `--fix` to repair what it can). See the served [client setup guide](docs/clients.md) for the manual commands.

## Documentation

- [Overview](docs/overview.md)
- [Architecture and GoAkt decision](docs/architecture.md)
- [Message protocol](docs/protocol.md)
- [Security model and end-to-end encryption](docs/security.md)
- [Relay smoke and live agent testing](docs/testing-relay.md)
- [Connect Codex, Claude Code, and Antigravity](docs/clients.md)
- [Local and VPS operation](docs/operations.md)

The same Markdown documentation is served by the Laravel application at `/docs`.
