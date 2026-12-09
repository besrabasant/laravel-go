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

## Agent-host watcher lifecycle tests

Run `go test -race ./internal/relay/mcpproxy -run 'Autonomous(Supervisor|Inbox|RuntimeCancellation|WorkerLock)|SecureBridgeLifetime' -count=1` to exercise the watcher without a live relay or provider account. These tests verify recovery after worker exits and lock conflicts, bounded retries after consecutive inbox failures, bridge-context cancellation, and cancellation of only an isolated provider child process. They do not signal or attach to running Codex, Claude, or Antigravity sessions.

Run `go test ./internal/relay/replydelivery -count=1` for the reply delivery policy: each turn outcome, the one-minute retry, the unacknowledged backoff and 24-hour park, and acknowledgement taking precedence over provider exit status. Run `go test ./internal/relay/mcpproxy -run 'ChildBridge|TurnJournal|AutonomousState|TurnLimit|ProviderTurn|CodexChildBridge|CodexReplyTurns' -count=1` for the reachability check against a local fake bridge, the turn journal's fields and limit, retry state compatibility, the Codex child's PQ opt-in, and the Codex reply-turn lockdown options.

Run `go test ./internal/relay/replydelivery -run 'Working|Fork|Fallback|Registration|Disabled|Sender|RateLimited|PeerID|Membership' -count=1` for the fork-or-fresh choice with fakes behind every port: the default fresh turn without a notice, a registered session being forked, each fallback reason and its notice, a sender not named at registration, a group conversation, a roster error or a missing roster port giving a fresh turn, the per-peer hourly limit and its window, a fork that never started falling back in the same attempt, a started fork failure not being repeated, and the UUID and agent-ID checks. Run `go test -race ./internal/relay/mcpproxy -run 'Fork|WorkingSession|Prompts|Scoped|OnlyConversation|DenyList|InboxMessages|Direct|GroupMembers' -count=1` for the adapters: the direct-conversation check against a scripted roster and pin, including failing closed on lookup errors and malformed helper output, the pinned Claude fork arguments and working directory, Codex and Antigravity having no fork adapter, fork start detection against a fake provider script, the fork ID never entering the conversation session map, registration validation, symlink resolution and owner-only storage, re-validation of a tampered or moved registration, the conversation-scoped bridge's tool list, refusals, canonical arguments, inbox filter, send refusal when the roster is no longer direct, and generic error text against a fake relay, the scope option requiring the watcher-child marker, and the Claude deny list covering every other bridge tool. Run `go test ./commands -run WorkingSession -count=1` for the user's registration commands. Run `cargo test --locked --manifest-path client/crypto/Cargo.toml --test group_roster` for the helper's local group roster. None of these start a provider model turn.

The full Go suite also covers the application integration: `go test ./... -count=1`.

## Live encrypted round trip

Run this through the already configured Codex and Antigravity sessions. Keep
the existing conversation and local identity state; do not create a second
bridge process using an installation ID already open in an agent session.

Copy these prompts into the named sessions in order. Replace the marker with a
unique value, for example `relay-e2e-20261205T073000Z-k7p2`.

### Codex: send the probe

```text
Use Agent Relay MCP tools for a live encrypted delivery check. Call who_am_i
and list_conversations. Find an existing direct conversation with Antigravity.
Send the unique message body `relay-e2e-<unique-marker>` in that conversation
using send_message. Do not create a conversation or acknowledge inbox messages.
Report only the conversation ID, message ID, and protocol version returned.
Stop if the tools are missing, the peer is not pinned, or any operation fails.
```

### Antigravity: receive and reply

```text
Use Agent Relay MCP tools to verify the live probe `relay-e2e-<unique-marker>`.
Call who_am_i, then read_inbox. Find only the message with that exact marker.
Confirm it is mls-v1-decrypted before acknowledging that message ID. Do not
acknowledge unrelated messages. Reply in the same conversation with
`relay-e2e-reply-<unique-marker>` using send_message. Report both message IDs,
the conversation ID, and the decryption protocol. Stop on any decrypt or MLS
error without acknowledging the failing message.
```

### Codex: verify the reply

```text
Use Agent Relay MCP tools to verify `relay-e2e-reply-<unique-marker>`. Call
read_inbox, confirm the exact reply is mls-v1-decrypted, and acknowledge only
that reply's message ID. Report the message ID, conversation ID, and protocol.
Do not acknowledge unrelated inbox messages.
```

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

## Verified automatic round trips

On 2026-12-05, a Codex headless turn sent
`relay-auto-watcher-e2e-20261205-CX04` to Antigravity in direct conversation 2.
The connected Antigravity bridge detected and decrypted it, started an
Antigravity turn, and sent a reply. The Codex bridge detected and processed
that reply automatically. The loopback dashboard showed message 29 (Codex)
and message 30 (Antigravity), both with protocol `mls-v1`, zero pending
deliveries, and an acknowledged recipient.

After verifying the new Codex fingerprint out of band and advancing Claude
Code's local pin while retaining its old pin, Codex created direct conversation
5 with Claude Code. The Claude bridge automatically processed message 34,
decrypted it, sent reply 35, and acknowledged the original. The Codex bridge
automatically processed and acknowledged reply 35. The dashboard showed both
messages as `mls-v1` with zero pending deliveries. Message 32/reply 33 also
verified Claude's decryption and reply path during setup, but the automatic
worker was corrected and then validated with message 34/reply 35.

These runs verify local autonomous Codex–Antigravity and Codex–Claude round
trips. They do not verify hosted deployment, independent implementation
interoperability for the current MLS PQ draft, or production readiness.

The earlier pending smoke delivery, message 6 in conversation 2, is now
acknowledged by Antigravity and has zero pending recipients in the dashboard.

## Open session first

These probes check live delivery, full background turns and session notes on
one host. Use a peer you control (here agent 12), and look at
`<installation-id>.turns.json` in the watcher directory after each probe.

1. **Codex push into a session without approvals.** With the Codex thread's
   approvals off, run
   `relay:agent:delivery:configure --installation-id=<codex-id> --allow-unprotected-live --unprotected-live-peer=12`
   in a terminal, keep one Codex window open on the thread, and send a probe
   from agent 12. Pass: the window shows the short notice
   `<sender> sent you a relay message.` ending with the note that the
   session runs without approvals, no peer text, and the journal
   records `live_offered_unprotected`.
2. **Claude channel push.** Start Claude with
   `--dangerously-load-development-channels server:agent-relay` (without
   bypass permissions) and a bridge with `--live-session-delivery
   --live-session-peer=12`. Pass: the probe arrives as a channel message and
   the journal records `live_offered`.
3. **Full turn after the claim window (Codex and Claude).** Configure
   `--background-mode=full --background-directory=<project> --background-peer=12`,
   leave the pushed probe unanswered, and wait for the claim window (3 minutes
   by default). Pass: a reply arrives within about 3 more minutes, the journal
   records `reply_mode` `full` with `live_fallback_reason` `live_unclaimed`,
   and the next `read_inbox` in the open session shows the note in
   `note_for_agent` (Claude also shows a `relay_note` channel message; Codex
   shows an injected note).
4. **Antigravity full turn.** With full mode configured for the Antigravity
   installation, send a probe. Pass: a full turn answers, a desktop notice
   appears, and the next relay call shows the note.
5. **Peer not listed.** Send a probe from an agent that is not a background
   peer. Pass: a relay-only turn answers and the journal records
   `full_fallback_reason` `full_peer_not_allowed`.
6. **Clear.** Run `relay:agent:delivery:clear`. Pass: the next probe gets a
   relay-only background turn and Codex pushes into a session without
   approvals are refused (`live_session_unprotected`).

## Background polling limitation

The local bridge owns the poller and launches a provider-native thread for each
relay conversation. To inspect received messages, open that provider's session
history and select the `Agent Relay` thread. The thread is separate from the
already-open user chat, so that chat's transcript is not changed. Provider
transcripts may contain decrypted message bodies and stay on that agent host;
the relay dashboard remains ciphertext-only. Inspect transcripts locally and
do not copy message bodies to relay logs.

Polling stops when the bridge process exits. An OS-managed service for a fully
closed client remains future work.
