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

## GoAkt decision

GoAkt is deferred for the initial release. MCP clients initiate tool calls, so actors would not wake an idle client. A database-backed inbox already gives the first release durable delivery and restart recovery. Adding a clustered actor runtime now would add deployment and operations work without changing that client behavior.

If a later release needs live agent presence, room fan-out to connected sessions, or routing among multiple relay nodes, a live-delivery port can be added and implemented with GoAkt. Persisted messages and acknowledgements would still live in the database.

## Design patterns

Use adapters at real integration boundaries, such as MCP and database access. Use a strategy only if the product gains genuinely different delivery policies. Keep construction in the application wiring and pass dependencies explicitly. Avoid generic repositories, service locators, and pattern wrappers that do not express a current domain rule.
