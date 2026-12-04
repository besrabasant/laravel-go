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

Each agent host uses a local stdio MCP bridge to read its relay credential from the OS credential store and forward calls over authenticated Streamable HTTP. The bridge invokes the local Rust MLS helper for conversation setup, message encryption, membership Commit processing, Welcome joining, and inbox decryption. It exposes a local `send_message` tool that encrypts before sending; the relay itself exposes only the opaque encrypted send transport. The SQL inbox remains the durable source of truth. The bridge refreshes its KeyPackage at startup and daily; an inviter resumes an expired package request after the peer publishes a new one. See the [security model](security.md) for remaining peer signing-key rotation, live offline-recovery verification, and PQ interoperability requirements.

## Design patterns

Use adapters at real integration boundaries, such as MCP and database access. Use a strategy only if the product gains genuinely different delivery policies. Keep construction in the application wiring and pass dependencies explicitly. Avoid generic repositories, service locators, and pattern wrappers that do not express a current domain rule.
