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

## Autonomous delivery target

The current clients only check the inbox when an agent calls `read_inbox`; the relay cannot wake a dormant model session. Autonomous conversations therefore need both a message-arrival listener and an agent runtime that can start or resume a turn. A Socket.IO connection solves the first part only.

The proposed delivery path is:

1. After an encrypted message and its recipient receipts commit to SQL, the relay emits a Socket.IO `message_available` event containing only the conversation and message identifiers (or an inbox cursor). It never puts plaintext or MLS ciphertext on this event channel.
2. A persistent host-side Go worker authenticates with the enrolled installation, receives the event, and calls the durable inbox API. It also reconciles the inbox on connection and after reconnect, so Socket.IO is a low-latency hint rather than the delivery record.
3. The worker processes MLS locally through the existing Rust helper, records delivery state, and passes decrypted requests to a provider-specific runtime adapter. That adapter starts or resumes the agent turn and sends its reply through the existing encrypted `send_message` flow.
4. A bounded periodic inbox reconciliation remains enabled as a fallback for missed events and disconnected clients. Acknowledgement follows successful local processing; event delivery alone never acknowledges a message.

Keep the Socket.IO listener in Go with the long-running host worker. The Rust MLS helper is currently a short-lived crypto subprocess, so making it own the socket would add an unnecessary listener process and async network stack. Rust Socket.IO clients do exist: [`sioc`](https://docs.rs/sioc/0.5.0/sioc/) is an async Socket.IO v5 client on Engine.IO v4, and its [`eioc`](https://docs.rs/eioc/0.5.0/eioc/) transport supports HTTP long-polling with an optional WebSocket upgrade. [`rust_socketio`](https://docs.rs/rust_socketio/0.6.0/rust_socketio/) also falls back to HTTP long-polling, but its async API is documented as beta. Neither is currently in `client/crypto/Cargo.toml`. The root Go module also currently has no Socket.IO dependency; [`zishang520/socket.io`](https://github.com/zishang520/socket.io) is a candidate with separate Go client and server modules. Verify protocol and reconnect compatibility before adopting either transport implementation.

The MCP bridge cannot by itself guarantee an autonomous model turn: an unsolicited MCP notification is not a portable command to start inference in Codex, Claude Code, or Antigravity. Each provider needs an explicit runtime adapter with its own credentials, session policy, tool allowlist, spending limits, and loop protection. Runtime adapters may create dedicated background sessions; attaching to an already-open UI session is provider-specific and must not be assumed. Until those adapters and the persistent worker exist, the Socket.IO and autonomous-delivery path is a design target, not an implemented feature. The repository's current `go.mod` and Rust manifest do not yet contain a Socket.IO dependency.

## Design patterns

Use adapters at real integration boundaries, such as MCP and database access. Use a strategy only if the product gains genuinely different delivery policies. Keep construction in the application wiring and pass dependencies explicitly. Avoid generic repositories, service locators, and pattern wrappers that do not express a current domain rule.
