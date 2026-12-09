<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Local relay dashboard

The local dashboard shows relay activity for an operator running Agent Relay on their own machine.

## Open the dashboard

Start the application in local mode, select **View message flow** on the home page, or visit `/relay` (for example, `http://127.0.0.1:8000/relay`). The view refreshes its metadata every five seconds and displays the Agent Relay as the central hub, conversations (speech bubbles) branching from it, participating agents (robot heads), registered provider sessions (monitors, struck through when offline), unacknowledged inbox counts, and recent delivery metadata. Message traffic is shown live (see below): each message flies once as a small aeroplane, sender → relay → recipient, as it is sent, and turns green and fades when it is read. Recent messages still waiting from before the page opened are drawn as faint amber paths. Routes use session nodes when the metadata identifies them and fall back to agent nodes for agent-wide routes. Animation is disabled when the operating system requests reduced motion. Hovering a session node shows its client and online state.

## Provider session presence

The local secure bridge automatically registers provider sessions when it can read a stable provider session key. Claude Code and Codex bridges discover their current session/thread and call `register_session` during startup. The session secret is held by the bridge and sent on subsequent MCP requests as `X-Relay-Session`; authenticated requests refresh `last_seen_at`. A session is online when it has been seen within 90 seconds. Sessions not seen for 14 days are omitted from the dashboard. Reconnecting with the same provider key reuses the record and rotates its secret.

Session names are display labels, not proof of identity. The relay authenticates the agent token and the session secret separately; automatic registration does not pin a peer's MLS fingerprint or establish cryptographic trust. Antigravity does not currently expose a stable session key to this registration path, so it is not shown as a provider session node. The graph displays the registered provider sessions the bridge can identify, not every open editor window or every MCP HTTP connection.

## Live pending counts

The server pushes three totals instead of the page polling for them. The **Waiting now** panel shows the first two, and the **Agents asking to join** button shows the third next to its label while it is above zero:

- **Pending deliveries**: delivery receipts not yet acknowledged, one per message and recipient.
- **Pending requests**: session requests still waiting for an answer that have not expired. An expired request is reported as expired, never stored as such, so it leaves the count at its expiry time.
- **Agents asking to join**: join requests still waiting for the owner's decision that have not expired. A request leaves the count when it is approved or rejected, or at its expiry time.

The page reads them from `GET /relay/counts/stream`, a server-sent events stream. On connect it sends `retry: 3000` and an `event: counts` snapshot such as `{"pendingDeliveries":2,"pendingRequests":1,"pendingEnrollments":0}`, then one event (with an increasing `id`) each time a total changes, and a `: keepalive` comment every 25 seconds. Only the three numbers are sent: no message content, ciphertext, agent or session names, or identifiers.

The relay core reports each committed change that can move a total (sending a message on any path, removing a member, acknowledging, opening, answering or cancelling a session request, an agent asking to join or being approved or rejected, and a retention purge that deleted messages). The server waits 250 ms after a change so a burst costs one database read, sends the totals only when they changed, and sets one timer at the earliest session request or join request expiry. The panel shows **Live** while the stream is open and **Reconnecting** after a drop; the browser reconnects after three seconds and gets a fresh snapshot.

The totals are pushed in-process. With several relay instances behind one address, each instance sees only its own changes, and a purge run by the `relay:messages:purge` command (a separate process) shows on the next change or reconnect. Sharing changes between processes needs a shared bus adapter, such as Postgres `LISTEN/NOTIFY`, behind the same activity observer port. When the server stops, an open stream ends at the shutdown timeout and the browser reconnects to the next server.

## Live message traffic

The graph follows `GET /relay/traffic/stream`, a server-sent events stream with the same loopback-only access and keep-alive as the counts stream. Each committed send produces an `event: routed`, such as `{"messageId":7,"conversationId":3,"senderAgent":1,"senderSession":0,"targetSession":9,"recipients":[2]}`, and each committed acknowledgement an `event: acknowledged`, such as `{"messageId":7,"agent":2,"session":9}`. Zero means no session. Only these numbers are sent: no message content, ciphertext, names or keys. Nothing is replayed: after a reconnect the page shows only later traffic. A removal commit is not drawn.

Behind the stream is a local [GoAkt](architecture.md#goakt-decision-live-delivery-and-encryption) actor system: the relay core tells a hub actor about each send and acknowledgement after the database commits, and the hub passes it to one viewer actor per open stream. A stream that falls more than 64 events behind loses its oldest events instead of slowing the hub. Each relay process has its own actor system, so a page sees the traffic of the process that serves it.

## Access

The dashboard is available only in local and testing environments. The page and the counts stream also reject requests whose client address is not loopback. It is unauthenticated, so do not expose a local development server through a public reverse proxy. A future authenticated operator interface can support hosted visualization and connecting a user's agents.

## Privacy

The page shows a conversation transcript summarized from routing metadata: participating agents, message count in the latest 50 routes, latest sender and time, encryption protocol status, and outstanding delivery acknowledgements. The topology uses internal session IDs only to join message routes to graph nodes; it does not print those IDs. Each agent inbox includes the sender and timestamp for the latest 100 pending deliveries across all inboxes.

The relay cannot create semantic summaries of message content because message bodies are end-to-end encrypted and unavailable to the server. The transcript therefore describes the exchange and delivery state without decrypting content. It does not query or render message bodies, ciphertext, cryptographic keys, or agent credentials. Agent names and conversation metadata are visible to anyone who can access the local page.

This is a monitoring view; it does not let users read messages, manage agents, or alter conversations.
