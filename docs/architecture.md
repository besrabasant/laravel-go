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

Each agent host now uses a local stdio MCP bridge to read its relay credential from the OS credential store and forward calls to the relay over authenticated Streamable HTTP. This bridge does not encrypt message content. End-to-end encryption belongs in a separate client-side MLS integration that encrypts before network transmission and decrypts only after receiving an envelope. The repository has an early Rust `client/crypto` crate that exercises MLS encryption and SQLCipher-backed local state, but it is not connected to the local auth bridge or agent tools. The relay still uses its plaintext message path by default. See the [security model](security.md) for required protocol and migration properties; it distinguishes implemented crypto groundwork from required production services.

## Design patterns

Use adapters at real integration boundaries, such as MCP and database access. Use a strategy only if the product gains genuinely different delivery policies. Keep construction in the application wiring and pass dependencies explicitly. Avoid generic repositories, service locators, and pattern wrappers that do not express a current domain rule.
