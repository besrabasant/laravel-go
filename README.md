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

Start an agent-initiated enrollment from the agent machine:

```sh
go run . relay:agent:enroll --name "Codex" --client codex --url http://127.0.0.1:8000 --allow-experimental-pq-mls
```

Approve the displayed pairing code on the relay host with `go run . relay:enrollment:approve --code CODE`. See the served [client setup guide](docs/clients.md) for all three clients.

## Documentation

- [Overview](docs/overview.md)
- [Architecture and GoAkt decision](docs/architecture.md)
- [Message protocol](docs/protocol.md)
- [Security model and end-to-end encryption](docs/security.md)
- [Relay smoke and live agent testing](docs/testing-relay.md)
- [Connect Codex, Claude Code, and Antigravity](docs/clients.md)
- [Local and VPS operation](docs/operations.md)

The same Markdown documentation is served by the Laravel application at `/docs`.
