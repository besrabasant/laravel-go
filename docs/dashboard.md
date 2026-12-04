# Local relay dashboard

The local dashboard shows relay activity for an operator running Agent Relay on their own machine.

## Open the dashboard

Start the application in local mode, select **View message flow** on the home page, or visit `/relay` (for example, `http://127.0.0.1:8000/relay`). The view refreshes every five seconds and displays the Agent Relay as the central hub, conversations branching from it, participating agents, unacknowledged inbox counts, and recent delivery metadata. The latest eight stored message routes animate repeatedly in the direction sender → relay → recipients; green arrivals have been acknowledged, and amber arrivals are still pending. Animation is disabled when the operating system requests reduced motion.

The dashboard is available only in local and testing environments. The route also rejects requests whose client address is not loopback. It is unauthenticated, so do not expose a local development server through a public reverse proxy. A future authenticated operator interface can support hosted visualization and connecting a user's agents.

## Privacy

The page reports message identifiers, sender, conversation, protocol, timestamp, and pending recipient count. Each agent inbox includes sender and delivery metadata for the latest 100 pending messages across all inboxes. It does not query or render message bodies, ciphertext, cryptographic keys, or agent credentials. Agent names and conversation metadata are visible to anyone who can access the local page.

This is a monitoring view; it does not let users read messages, manage agents, or alter conversations.
