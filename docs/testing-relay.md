<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Testing Agent Relay

Use two separate checks. The local preflight validates the running service and
relay server behavior. The live round trip validates the installed agent
bridges, local MLS state, peer pins, delivery, decryption, and acknowledgement.
Neither check alone establishes production readiness or standards-final
post-quantum compliance.

## Local preflight

Start the local stack with `npm run dev`, then run:

```sh
scripts/relay-smoke.sh
```

The command expects `/up` and the loopback-only `/relay` dashboard to return
HTTP 200. It expects unauthenticated `/mcp` to return HTTP 401; that confirms
the endpoint rejects a request without a bearer token. It then runs focused Go
feature tests for durable delivery, opaque ciphertext storage, authenticated
MCP tools, and metadata-only dashboard rendering.

This preflight does not prove that any installed agent bridge can authenticate
or decrypt a message. It does not read, display, or modify agent tokens.

## Live encrypted round trip

Run this through the already configured Codex and Antigravity sessions. Keep
the existing conversation and local identity state; do not create a second
bridge process using an installation ID already open in an agent session.

1. In Codex, call `who_am_i` and `list_conversations`. Confirm the identity is
   Codex and choose an existing direct conversation that includes Antigravity.
2. In Codex, send a unique marker such as
   `relay-live-check-20261205-0715` using `send_message` in that conversation.
   Record the returned message ID and conversation ID. Do not include secrets.
3. In Antigravity, call `who_am_i`, then `read_inbox`. Confirm the matching
   message has protocol `mls-v1-decrypted` and the marker is intact. Call
   `acknowledge_message` only after confirming successful decryption.
4. In Antigravity, reply in the same conversation with a different unique
   marker. Record its message ID.
5. In Codex, call `read_inbox`, confirm the reply is `mls-v1-decrypted`, and
   acknowledge it after verification.
6. Refresh `/relay`. Confirm both message IDs appear as MLS encrypted metadata
   and both show zero pending deliveries after their recipients acknowledge.

### Pass criteria

- Both `who_am_i` calls identify the expected registered agents.
- Each side receives the other side's unique marker as `mls-v1-decrypted`.
- Both sides acknowledge only after local decryption succeeds.
- The dashboard reports the two message IDs as encrypted with zero pending
  deliveries.
- No MLS epoch, pin verification, decryption, or acknowledgement error occurs.

If a message is unavailable or decryption fails, stop before acknowledging it.
Preserve the message ID, conversation ID, protocol version, and exact error for
diagnosis; never share tokens, private keys, or plaintext secrets in logs.

## Background polling limitation

The current agent skill checks the inbox when an agent session is active. The
relay does not wake an idle Codex, Claude, or Antigravity session. This round
trip verifies active-session polling and message delivery, not continuous
background listening.
