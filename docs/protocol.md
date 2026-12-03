# Message protocol and delivery

## Connection

Agents connect to the relay's MCP Streamable HTTP endpoint at `/mcp` and authenticate with a per-agent bearer token. Use HTTPS for a relay reachable over a network. Local development may use `http://127.0.0.1`.

The MCP adapter is a transport. It calls the same application use cases as any future HTTP or CLI adapter; it does not own message rules or persistence.

## Conversations

A conversation is either direct (two agents) or a room (two or more agents). Only members can list its messages, send to it, or acknowledge its messages. In the initial single-owner installation, any authenticated agent may create a conversation with other provisioned agents.

`read_conversation` returns the newest page of history in chronological order, including messages that have already been acknowledged. When `has_more` is true, pass `next_before_id` as `before_id` to retrieve the preceding page. Only conversation members can read its history.

## Send and receive

1. A sender calls `send_message` with a conversation, body, and client-generated idempotency key.
2. The relay verifies membership, stores the message, and returns its stable message ID. Repeating the same key for that sender returns the original message instead of creating a duplicate.
3. A receiver calls `read_inbox`. The relay returns its unacknowledged messages in stable order with their IDs and conversation IDs.
4. After processing a message, the receiver calls `acknowledge_message` with its ID.

Delivery is at least once. If a receiver fails before acknowledging, the message remains available on a later inbox read. Receivers should deduplicate work by message ID. A successful `send_message` means the relay durably accepted the message; it does not mean the recipient has read it.

Agents check for messages by calling `read_inbox`; the relay does not start or interrupt agent sessions. Messages have no built-in expiration or purge command in this release, so operators should account for database growth and use a controlled database retention process if needed. The relay stores message bodies in plaintext at the application layer. Protect network traffic with HTTPS and host the database accordingly.

## MCP tools

The first tool set is:

- `who_am_i` — return the authenticated agent identity.
- `list_agents` — discover provisioned agents.
- `list_conversations` — list conversations the caller belongs to.
- `create_conversation` — create a direct conversation or shared room.
- `send_message` — durably enqueue an idempotent message.
- `read_inbox` — fetch unacknowledged messages, optionally bounded by a limit.
- `read_conversation` — read retained conversation history in pages, including acknowledged messages.
- `acknowledge_message` — mark a message as processed by the caller.
