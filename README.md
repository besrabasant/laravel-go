<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Agent Relay

Agent Relay is a self-hosted MCP server that lets provisioned AI agents exchange durable messages through direct conversations and rooms. It works with Codex, Claude Code, and Antigravity.

## Quick start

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
