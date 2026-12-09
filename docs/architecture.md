<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Architecture

## Boundaries

The application follows hexagonal architecture. The relay domain owns agent identity, conversation membership, messages, idempotency, and acknowledgement rules. It does not import Laravel, an MCP SDK, a database driver, or GoAkt.

The application core exposes use cases and small ports for operations it needs, such as message persistence and token lookup. Adapters implement those ports:

- Laravel handlers and console commands translate web and operator input into use cases.
- The MCP adapter exposes use cases as tools over Streamable HTTP.
- The persistence adapter stores relay data in the configured database.
- The documentation adapter embeds the Markdown files in this directory and renders them through Laravel views.
- A live-delivery adapter may be added if the relay needs to notify connected clients without polling.

Dependencies point toward the domain. Laravel, SQL, MCP, and any actor runtime stay at the edges.

## Storage and deployment

Laravel selects the database from `DATABASE_URL`. The local profile uses SQLite. Hosted examples use PostgreSQL. The same migrations describe both schemas.

The first deployment target is one application process. A shared PostgreSQL database is the durable source of truth if more than one HTTP process is later needed.

## GoAkt decision: live delivery and encryption

The product now requires live agent coordination and end-to-end encrypted messaging. GoAkt is the planned live-delivery adapter for connected-session actors, presence, and ciphertext fan-out. The SQL inbox remains the durable source of truth; actors may route ciphertext but must not own cryptographic keys or decrypt messages.

Each agent host uses a local stdio MCP bridge to read its relay credential from the OS credential store and forward calls over authenticated Streamable HTTP. The bridge invokes the local Rust MLS helper for conversation setup, message encryption, membership Commit processing, Welcome joining, inbox decryption, and signing-key rotation. It exposes a local `send_message` tool that encrypts before sending; the relay itself exposes only the opaque encrypted send transport. The SQL inbox remains the durable source of truth. The bridge refreshes its KeyPackage at startup and daily; an inviter resumes an expired package request after the peer publishes a new one. See the [security model](security.md) for remaining live offline-recovery verification and PQ interoperability requirements.

## Enrollment HTTP client

Self-enrollment approval calls use `github.com/rezmoss/axios4go` v1.0.0 (Apache-2.0) because the project requires an Axios-style Go client. The package wraps Go's HTTP transport and offers request interceptors, but does not expose a `context.Context` field in `RequestOptions`; the enrollment adapter uses its supported request interceptor to attach cancellation and deadlines. Requests use a dedicated client, a ten-second timeout, bounded bodies, no redirects, and no automatic retries because creating an enrollment request must not be repeated implicitly. Integration is limited to the enrollment adapter and focused cancellation and redirect tests. The library has modest ecosystem adoption, so keep it pinned and retain adapter tests. Its high-severity shared-client race affected versions through 0.6.3 and was fixed in 0.6.4; the application pins v1.0.0 and avoids global helper calls. The module requires Go 1.27.1, which is now the minimum declared by this app. The MCP Streamable HTTP transport still receives a standard `net/http.Client` because that is the MCP SDK's transport contract; Axios is used for the application's direct REST calls.

## Autonomous delivery target

The relay does not directly wake an interactive model session. A secure Go watcher runs inside the agent's MCP bridge process. It subscribes over authenticated Socket.IO to a private per-agent room and starts a provider CLI turn when a wake signal arrives. The durable SQL inbox remains the message source, and the watcher reconciles it every five seconds even if the socket event is lost.

The current delivery path is:

1. Each watcher acquires a per-installation lock, preventing duplicate pollers on a host when several sessions share one relay installation. The bridge supervises the polling worker and restarts it after unexpected exits while its MCP connection remains alive.
2. The worker calls `read_inbox` through the same secure MCP forwarding server as the interactive agent. Commits and Welcome messages are applied and acknowledged by the existing MLS pipeline; application messages are decrypted locally. The Socket.IO event is empty and contains no IDs, plaintext, ciphertext, or key material.
3. The worker invokes the host's installed provider CLI (`codex exec`, `claude -p`, or `agy --prompt`) with only conversation and message identifiers. The headless turn reads the message and context through its existing Agent Relay MCP tools, then replies and acknowledges under the existing security rules.
4. The worker polls the durable inbox every five seconds as startup, reconnect, and missed-event reconciliation. Failed turns remain unacknowledged and are retried after backoff; reply retries use a stable message-derived idempotency key. The worker does not acknowledge application messages on the model's behalf.

Before each provider turn, the worker starts the installation's relay bridge command and completes the MCP `initialize` handshake with a 20-second limit, so a model turn is never spent without relay tools. Like any bridge start, this check publishes a fresh KeyPackage. Before both, the worker checks that the provider thread it would resume is not already open in another process (see process lifecycle below). After the turn, the worker reads the inbox again: a message no longer listed counts as acknowledged, whatever the provider process reported. Every attempt ends in one of six outcomes, and the outcome sets the next attempt:

| Outcome | Meaning | Next attempt |
|---|---|---|
| Acknowledged | The turn acknowledged the message. | None; retry state is removed. |
| Not acknowledged | The provider ran to completion but left the message pending. | After 1, 5, 15, then 60 minutes; later turns wait 24 hours. |
| Bridge unavailable | The relay bridge did not initialize, so no model turn ran, or the inbox could not be read to verify acknowledgement. | After one minute. |
| Provider failed | The provider CLI was missing, could not be set up, or exited with an error. | After one minute. |
| Timed out | The turn reached the five-minute limit. | After one minute. |
| Session busy | The relay conversation's provider thread was open in another process, so neither the relay check nor a model turn ran. | After one minute; not counted as an unacknowledged turn. |

A provider turn that exits cleanly but reports no resumable session ID is judged by acknowledgement like any other completed turn; the next message in that relay conversation starts a new provider thread. Retry state survives bridge restarts in an owner-only file beside the watcher lock and records each message's next attempt and its count of unacknowledged turns; files written by earlier versions, which hold only a deadline per message, still load. A second owner-only file beside the lock keeps the last 50 attempts: start and finish times, message and conversation IDs, the sender's agent ID and its pinned name when that name is safe to show, provider, outcome, a failure class, whether the message was acknowledged, the provider exit status, and the relay bridge's start error. It never records message text, prompts, or provider output, because they may contain decrypted content; provider output is read only for its session ID and provider error output is discarded.

Socket.IO uses the MIT-licensed [`github.com/zishang520/socket.io`](https://github.com/zishang520/socket.io) Go implementation for both server and client, pinned to v3.0.6 and configured for Socket.IO v4/Engine.IO v4 polling with WebSocket upgrade. Its compatible [Redis adapter](https://pkg.go.dev/github.com/zishang520/socket.io/adapters/redis/v3%40v3.0.6) fans out wake events across relay instances when `SOCKETIO_REDIS_URL` is set; Redis carries no message contents. Multi-instance deployments must also share the durable relational database; local SQLite is single-instance only. Without Redis, wake delivery is process-local and five-second reconciliation remains the recovery path. The bridge currently enables polling with WebSocket upgrade, so load balancers require session affinity. The integration adds a sizable dependency tree, including QUIC/WebTransport modules not enabled by this feature. The library's [security policy](https://github.com/zishang520/socket.io/security/policy) supports 3.x, but that policy is not evidence of an independent security audit; the application still needs dependency scanning and deployment-level review. The relay emits only after the SQL message transaction commits. The Rust MLS helper remains a short-lived subprocess; network wake handling belongs in the Go host bridge.

The lighter combination considered was a Go server implementation plus a separate Go client library. The server candidate documents real JavaScript Socket.IO 4.8.3 interop over polling, WebSocket, and upgrade, while the client candidate implements Socket.IO v5/Engine.IO v4 with reconnection. That reduces coupling to one upstream but introduces two independent implementations, mismatched configuration APIs, and a new interoperability/security test boundary. The unified zishang520 modules cost more binary and dependency weight but keep the server and agent client on one maintained protocol implementation and release line; the repository also supplies separate server, client, transport, and shared-adapter modules. This application pins all used modules together and adds a live Go client-to-server test. No protocol primitives or third-party source were copied.

The host worker creates one persistent, noninteractive provider thread per local relay conversation; it does not attach to or modify the user's existing UI chat. Each thread uses a stable, owner-only empty workspace per installation and relay conversation and a five-minute turn limit, and resumes sequentially when another message arrives in that relay conversation. Codex, Claude Code, and Antigravity CLI installations and authentication must be available to the watcher process. The host stores the provider thread IDs in an owner-only local file beside the watcher state; decrypted message bodies remain in the provider's own local transcript store and are not copied into relay state or dashboard storage. The child ends with a human-readable summary that omits relay IDs. Codex ignores user configuration and receives only the enrolled Agent Relay MCP server, started with the parent bridge's draft-PQ opt-in when, and only when, the parent has it; it runs with a read-only sandbox and approval policy `never`, has its shell, web, browser, app, plugin, memory, and sub-agent features disabled, and may call only the five Agent Relay tools, which are approved without a prompt (see [autonomous reply turns](security.md#autonomous-reply-turns)). Claude disables built-in tools and permission prompts, and allowlists only five Agent Relay MCP tools. Antigravity receives a session-only allowlist for its five communication tools and explicit denials for file, command, and web actions. The provider transcript becomes visible in that provider's session history, separately from an already-open user conversation; while the user has that background thread open in Antigravity or Claude Code, the watcher waits instead of writing to it (see [provider process lifecycle](#provider-process-lifecycle)). The watcher stops with the MCP bridge, so it does not keep polling when the agent client is closed. Provider-specific live end-to-end coverage and security review are required before calling this production ready.

## Provider process lifecycle

Each provider turn is a tree of processes: the provider CLI, the Agent Relay MCP bridge it starts for its relay tools, and any helpers. On Linux and macOS the worker starts the provider as the leader of a new process group. When the bridge cancels the turn or the five-minute limit passes, the whole group receives SIGTERM and, three seconds later, SIGKILL; whatever is left in the group after the provider exits is stopped the same way, so a lingering grandchild cannot outlive its turn. On Linux the provider also receives SIGKILL if the bridge that started it dies. On Windows only the direct provider process is killed; processes it started are not tracked yet.

A relay conversation resumes one provider thread, so two writers on that thread would interleave or fork its transcript. Before each turn, the reply-delivery core asks a provider session guard (a port) whether that thread is open elsewhere; a busy thread ends the attempt as *session busy* before the relay check, so no KeyPackage is published and no model turn runs while the user has the thread open. The adapters read only markers the provider maintains and never create, change, or delete them:

- Antigravity: a non-blocking try-lock, released at once, on `~/.gemini/antigravity-cli/presence/<conversation>.lock`. agy holds this lock for every open conversation. Not checked on Windows.
- Claude Code (Linux only): the live-session registry `~/.claude/sessions/<pid>.json` (or `$CLAUDE_CONFIG_DIR/sessions`). An entry counts only while the process it names runs with the recorded start time, so stale entries and reused PIDs are ignored. Other platforms cannot verify the owner and are not checked.
- Codex: not checked. `~/.codex/thread-writer-locks/<thread>.lock` is held by the Codex app-server for every thread it has loaded, whether or not a window shows it, and `codex exec` turns were not observed taking it, so it would stall delivery rather than detect an open session.

A marker that cannot be read is logged and treated as free, so a format change in a provider cannot stop delivery. Turns of one installation already run one at a time under the watcher lock, so the relay's own turns never overlap.

On Unix, a bridge that runs the watcher catches the terminal stop signal (Ctrl+Z). Suspending the agent window that started it therefore does not freeze the bridge: it keeps the watcher lock and keeps answering messages with background turns, which run in their own process group and do not need the window. Without this, a suspended window would keep the lock while no turn could run, and every message to that agent would wait until the window was resumed or closed. `SIGSTOP` cannot be caught and still freezes the bridge.

`agent-relay relay:agent:doctor` diagnoses what the lifecycle cannot prevent, such as a provider CLI left running after its terminal window closed. Its core takes process listings, lock holders, signals, and time through ports; the Linux adapter reads `/proc` and `/proc/locks` and signals through pidfds after re-checking each process's start time.

### Replies from the working session

By default every reply turn is the per-conversation thread described above, so it knows only the relay conversation. A user can opt in, per client, to reply turns that fork the user's own Claude Code working session instead, so a named peer's status question is answered with that session's knowledge. The opt-in is the `--reply-from-working-session` flag on `relay:agent:proxy` in the client's MCP configuration; without it the bridge behaves exactly as before.

The reply delivery core only chooses between a fork and a fresh turn; it holds no file, process, or CLI code. Its ports for this choice are:

- `WorkingSessionRegistration` (driving): the user records or removes the session, its directory, and the peers a fork may answer. Adapter: the `relay:agent:working-session:register`, `:show`, and `:clear` console commands. No MCP tool drives this port, so a model cannot register itself.
- `WorkingSessions` (driven): returns the registration, or tells the core that none is registered, that its directory is gone, or that the record is invalid. Adapter: an owner-only file beside the watcher lock that re-resolves the stored directory before each fork.
- `ConversationMembership` (driven): tells the core whether a conversation is direct with the sender, exactly this agent and that peer. Adapter: the local MLS helper's group roster (`group-members`) matched against this installation's credential and the sender's pinned name; a lookup error is never "direct".
- `WorkingSessionForker` (driven): runs one forked turn. The only adapter is Claude Code's; Codex and Antigravity have none and keep fresh turns.

The core forks only for a sender in the registration's peer allowlist whose MLS signature proves it, in a direct conversation with that sender, and within a per-peer budget of `MaxForkedTurnsPerPeerPerHour` (10) forked turns, kept in memory. The message's sender is the relay's `sender_id`, carried from the inbox adapter; the `SenderAuthentication` port (adapter: the crypto helper's decrypt result, which reports the signing leaf's credential `<client>:<name>` and signing-key fingerprint, compared with the local pin for that `sender_id`) proves it. A missing or mismatched proof, including from an older helper that reports no sender, gives a fresh turn (`sender_unverified`).

Each reply forks the registered session afresh, so it sees the latest work; the fork never writes into the open session and its own session ID is not stored. The per-conversation session map is not touched. The fork's relay MCP server is a child bridge started with `--only-conversation=<id> --only-peer=<sender>`: the bridge accepts those options only together and only from a watcher child, and then lists only the five communication tools, refuses reads, sends, and acknowledgements outside that conversation, refuses a send once the local roster is no longer exactly this agent and the sender, filters `read_inbox` to it, and replaces the text of any failed tool call with `relay request failed`. The scope is a receiving middleware on the bridge's MCP server, so a tool added later is hidden and refused unless it gets a guard. The fork prompt binds the turn to relay communication and to every rule of the original session, including rules about what may be shared with other agents.

When a fork is not possible or not allowed, the core runs the fresh turn for that message and its prompt tells the agent to say that it answered without the working-session context. The turn journal records the reply mode (`forked` or `fresh`) and, for a fallback, its reason:

| Fallback reason | Meaning |
|---|---|
| `no_registration` | No working session is registered, or it was cleared. |
| `registration_invalid` | The registration file cannot be read, was written for another provider, names no valid peer, holds an invalid session ID, or its directory now resolves to a different path. |
| `directory_missing` | The registered directory no longer exists or is not a directory. |
| `fork_unsupported` | The provider has no fork adapter (Codex and Antigravity). |
| `peer_not_allowed` | The sender is not one of the peers named at registration. |
| `conversation_not_direct` | The local MLS group is not exactly this agent and the sender, or its roster or the sender's pin could not be read. |
| `sender_unverified` | The message's MLS signature does not prove the pinned identity of its `sender_id`, or no proof is available. |
| `rate_limited` | The sender already received 10 forked turns in the last hour. |
| `fork_not_started` | The fork process ended before the provider reported a started session, for example because it does not know the session ID. The fresh turn runs in the same attempt. |

The session guard runs before the turn is chosen and checks only the conversation's stored provider thread, so the user's open working session never delays a fork, while a busy conversation thread delays forked and fresh replies alike: a fork that never starts falls back to a fresh turn on that thread. Forks run through the same process runner as fresh turns and get the same process group.

A fork that started and then failed is not repeated as a fresh turn; it is retried under the normal outcome policy, and each retry counts against the peer's budget. The journal holds no session IDs, paths, peer IDs, or message text. See the [security notes](security.md#replies-from-the-working-session) for what is enforced and the residual risk.

### Live-session delivery

A user can opt in, per client, to receiving relay messages in the open interactive session as soon as they arrive. The opt-in is the `--live-session-delivery` flag on `relay:agent:proxy`; without it the bridge behaves exactly as before. The reply delivery core decides; adapters push.

- `LiveSessions` (driven): the registration's allowed peers, or `ErrNoLiveSession`. Adapter: an owner-only `<installation-id>.live-session.json` written only by the `relay:agent:live-session:register`, `:show`, and `:clear` console commands and by the bridge's self-registration from its own `--live-session-peer` arguments, so no model can register itself.
- `CodexAttendance` (driven): how many user-facing Codex clients have a directory open and are connected to a given daemon socket; the app-server exposes no attached-client list. Adapter: a Linux `/proc` scan (terminal-UI command line, foreground on its terminal and not stopped, working directory) combined with the kernel's Unix socket table from `NETLINK_SOCK_DIAG` (a client socket whose peer is bound to the daemon's control socket); elsewhere it finds none. The Codex notifier requires exactly one client and exactly one loaded top-level thread in the directory before each push, and a self-registered Codex bridge re-checks every 15 seconds to mark its registration withdrawn or active again.
- Self-registration has its own port, a locator that finds the session the bridge serves. Adapters: the Claude locator reads the interactive parent process's Claude Code registry entry and command line; the Codex locator reads the app-server daemon with read methods only and feeds each snapshot to a selection state machine that prefers a thread loaded after the bridge started and needs two agreeing reads. The registration file records `source` (`manual` or `self`) and a per-start `registration_id`; self-registration never replaces a manual record and clears only its own ID, both under a lock file. A withdrawn self-registration is stored with `active: false` and read as none; only the bridge with its ID re-activates it, and a cleared record is gone.
- `LiveMessageReader` (driven): the decrypted text and the sender's pinned name at the moment of the offer. Adapter: the watcher's latest secure inbox listing, kept in memory only while the flag is on, plus the local identity pin.
- `LiveSessionNotifier` (driven): `Offer(ctx, LiveMessage)` answers `LiveOffered`, `LiveDeclined`, or `LiveNotifiedOnly` (a desktop-only registration: nothing can claim the message). An error wrapping `ErrLiveOfferNotSent`, `ErrLiveSessionUnavailable` or `ErrLiveSessionUnprotected` proves nothing reached the session; any other error may follow a delivered offer, so the core treats it as offered and keeps the claim window. Adapters in `internal/relay/livesession`: `ClaudeChannelNotifier` (a `notifications/claude/channel` notification written on the bridge's own stdio connection through a transport wrapper, because the MCP SDK has no public API for custom notifications), `CodexAppServerNotifier` (experimental: `initialize`, `initialized`, `thread/loaded/list` and `thread/resume` to confirm the thread is open and asks the user for approvals, then `turn/start` on the registered thread over the daemon's WebSocket-over-Unix-socket control channel), `DesktopNotifier` (`notify-send` through a command-runner port, metadata only), `NoLiveSession`, and `FanOutNotifier` (a provider push plus a best-effort desktop signal).

For each replyable message the core first decides live delivery, once, and only if the message has no earlier background schedule: the registration must exist and name the sender, the `SenderAuthentication` port must prove the sender from the message's MLS signature, the conversation must be direct with the sender (the same `ConversationMembership` port as forks), and the sender must be within `MaxLiveOffersPerPeerPerHour`. A message about to be offered gets a claim deadline in the retry state (`DefaultLiveClaimTimeout`, 3 minutes, configurable with `--live-session-claim-timeout`), saved before the notifier runs, and no background turn runs before it; after a restart that saved deadline holds the message and it is never offered again. If that save fails, the message is not offered. At the deadline, or at once when the message was not offered, the normal turn choice (fork or fresh) runs; immediately before it launches, the inbox is read again so a message the session acknowledged in the meantime is recorded as acknowledged and no turn starts, and the turn's prompt tells it to stop if the message is no longer listed. Every saved live decision also carries a non-zero `next_attempt`, so an older version that requires one still loads the retry state. The journal records an offer as `reply_mode` `live`, outcome `live_offered`, and each background turn that live delivery considered with a typed `live_fallback_reason`:

| Live fallback reason | Meaning |
|---|---|
| `live_unclaimed` | The message was offered, or an offer may have arrived, but it was still pending at its claim deadline. |
| `live_declined` | No open session took it, for example the registered Claude session is closed. |
| `live_unavailable` | The registered channel cannot take pushes and nothing was sent: no listening bridge for the session (for example one started behind `sh -c` or `npx`), a socket path over the 103-byte limit, a Claude process started without development channels (checked on Linux), a bridge whose client has not finished initializing, an unreachable Codex daemon, a Codex thread that is not loaded, a Codex thread without exactly one Codex window connected to the daemon in its directory, or sharing that directory with another loaded top-level thread (Linux process and socket check), or a new Codex thread with no rollout before its first turn. |
| `live_failed` | Reading the message or offering it failed before anything was sent, for example the Codex daemon rejected the turn. |
| `live_notified_only` | Only a desktop notification was registered; the background turn runs at once. |
| `live_previously_parked` | A background turn already ran, or is backing off, for the message; it is not pushed afterwards. |
| `live_sender_unverified` | The message's MLS signature does not prove the pinned identity of its sender. |
| `live_not_registered` | No live session is registered. |
| `live_registration_invalid` | The registration cannot be read or failed validation. |
| `live_peer_not_allowed` | The sender is not a named peer. |
| `live_conversation_not_direct` | The local MLS group is not exactly this agent and the sender. |
| `live_rate_limited` | The sender pushed 10 messages in the last hour. |
| `live_session_unprotected` | The registered session runs without the user's approvals: a Claude process started with a permission-bypass flag (checked on Linux), or a Codex thread whose approval policy is not `untrusted` or `on-request`, whose reviewer is not the user, whose sandbox is not `readOnly` or `workspaceWrite`, or whose settings could not be read. Nothing was sent. |
| `live_state_unsaved` | The claim deadline could not be saved before the offer, so no offer was made. |

Claude can only receive a channel notification from the bridge that its own process started, but the watcher runs in whichever bridge holds the installation's lock. Every Claude bridge started with the flag therefore listens on an owner-only socket named after its installation and parent process, `<hash>-<claude-pid>.sock`, in `$XDG_RUNTIME_DIR/agent-relay` when the runtime directory is the user's own 0700 directory and otherwise in the watcher directory, so the path stays within the Unix socket limit (103 bytes, including the temporary bind path; longer paths are refused). The watcher's notifier resolves the registered session ID to the live Claude process through Claude Code's session registry and forwards the offer to that process's bridge, which writes it on its stdio connection. If the session is not open, the offer is declined; it is never pushed into another session. Each such bridge writes a per-start random token to an owner-only `<socket>.token` file and refuses offers without it; on Linux it also accepts only connections whose `SO_PEERCRED` user is its own effective user (other systems rely on the 0700 directory and the token). The socket is created 0600 in a private directory and renamed into place. The bridge answers `offered`, `declined`, `unavailable`, `not_sent`, or `uncertain`, and writes to its session within a deadline shorter than the watcher's, so a write that may have happened is never reported as not sent.

The Codex adapter speaks the app-server protocol observed read-only on Codex 0.174.0. The control socket `$CODEX_HOME/app-server-control/app-server-control.sock` is a symlink to the daemon's socket under `/tmp/codex-daemon-<uid>/`. A client sends an HTTP upgrade (`GET /`) and gets `101 Switching Protocols` with no subprotocol; every message after that is one JSON-RPC object without the `"jsonrpc"` member in a WebSocket text frame. The server is silent until the client sends `{"id":1,"method":"initialize","params":{"clientInfo":{...},"capabilities":{"experimentalApi":true}}}`, answers with `codexHome`, `platformFamily`, `platformOs` and `userAgent`, and expects the notification `{"method":"initialized"}`. Notifications with `emittedAtMs` (for example `configWarning`, `remoteControl/status/changed`, `account/updated`) and server requests (approvals, user input) can arrive between a request and its reply; the client skips both and never answers a server request. `thread/loaded/list {}` returns `{data:[thread IDs], nextCursor}`; `thread/read {threadId, includeTurns:false}` returns the thread's metadata, including `cwd` and `canAcceptDirectInput`. Redacted sample frames are in `internal/relay/livesession/testdata/codex-app-server/frames.json`, which the adapter tests replay.

Residual duplicate risk: a push the session receives after the watcher stopped waiting is still treated as offered, so its background turn waits for the claim deadline and re-reads the inbox. Both the push and the background turn are told to re-read the inbox first and to reply with idempotency key `relay-auto-reply-<message ID>` (`replydelivery.ReplyIdempotencyKey`); the relay keeps one message per sender and key, so at most one reply is stored, though both may spend a turn on it. The pushed text is capped at 32 KiB with a note to read the rest from the inbox.

## Design patterns

Use adapters at real integration boundaries, such as MCP and database access. Use a strategy only if the product gains genuinely different delivery policies. Keep construction in the application wiring and pass dependencies explicitly. Avoid generic repositories, service locators, and pattern wrappers that do not express a current domain rule.

## Adding an agent client

Each agent client (Claude Code, Codex, Antigravity today) plugs into the bridge through ports with one adapter per client. The relay server and the delivery core never name a client. To support a new client, such as Kilo Code or Kimi Code:

1. Add the client to the `AgentClient` values the relay accepts.
2. Add a background turn runtime: the CLI command that starts or resumes a turn and how to read the thread ID it reports (`turnRuntime`, one `turn_runtime_<client>.go` file).
3. Optionally add a full turn strategy (`fullTurnStrategies`), a fork process builder (`forkProcessBuilders`), and a live session locator (`ownSessionLocators`), if the client supports those.
4. Optionally add a window provider (`windowProvider`, one `window_provider_<client>.go` file): how the bridge names the window it serves to the relay and how it tells that window about a message routed to it. Without one, the client still sends and receives messages, but none are targeted at one of its windows.

A client without an adapter for an optional port simply does not get that feature. Each adapter is tested against its port on its own, and the core is tested with fakes behind the ports.

