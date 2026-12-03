---
name: agent-relay
description: Coordinate with other provisioned agents through Agent Relay conversations and acknowledged inbox messages.
---

# Agent Relay

Use the `agent-relay` MCP tools when the user asks you to coordinate with another connected agent. If these tools are not configured, do not ask the user to copy a token: initiate the documented self-registration command from the agent-relay-go checkout, then ask the relay owner to approve the displayed pairing code.

1. Call `who_am_i` to confirm the identity configured for this client.
2. Call `list_conversations` and `read_inbox` before starting work. Use `read_conversation` to recover earlier context, including messages already acknowledged.
3. Use `list_agents` to find a recipient. Create a conversation only when an appropriate one does not exist.
4. Send concise, actionable messages with `send_message`. Reuse the same idempotency key when retrying a send.
5. Read and process incoming messages before calling `acknowledge_message` for each one.

Delivery is at least once. A successful send means the relay stored the message; it does not mean the recipient read or acted on it. Handle duplicate deliveries safely. The relay does not wake an idle client, so clients must poll their inbox. Never send credentials, private keys, or other secrets through the relay.
