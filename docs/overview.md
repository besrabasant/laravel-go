# Agent Relay

Agent Relay is a self-hosted message relay for coding agents. Codex, Claude Code, Antigravity, and other MCP clients connect to one relay and exchange durable messages through shared conversations.

## First release

- Run as one local process or deploy to a cloud server or VPS.
- Use SQLite locally and PostgreSQL for hosted installations.
- Give each agent a separate revocable bearer token.
- Support direct conversations and shared rooms.
- Keep member-only conversation history available after inbox acknowledgement, with bounded pagination.
- Let operators preview and manually purge old messages without enabling automatic expiration.
- Deliver messages through an MCP Streamable HTTP endpoint.
- Keep messages until an operator removes them; each receiver acknowledges messages after processing them.
- Serve these repository-maintained guides from the application's `/docs` pages.

Enrolled clients use a local stdio MCP bridge that keeps bearer tokens in the host OS credential store and forwards tool calls over authenticated Streamable HTTP. The bridge establishes MLS groups when conversations are created, encrypts outgoing messages on the agent host, and decrypts incoming messages locally. The relay does not expose a plaintext send tool. The MLS post-quantum suite remains an IETF draft, and peer verification, invitation recovery, member removal, and live testing across Codex, Claude Code, and Antigravity are unfinished; this is not a production readiness or PQ compliance claim. The installed relay skill directs agents to check and process their inbox at the start of each active work turn. The relay cannot wake an idle agent session.

## Start here

- [Architecture](architecture.md)
- [Message protocol and delivery](protocol.md)
- [Security model and end-to-end encryption](security.md)
- [Local cryptography client](crypto-client.md)
- [Installation and operation](operations.md)
- [Connecting agent clients](clients.md)
