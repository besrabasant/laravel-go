// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { agentKey, type Dimensions, dimensions, graphPositions, type Point, sessionKey } from './topologyGraph';
import type { Flight } from './trafficFlights';
import type { Agent, RelayMessage, RelaySession } from './types';

/** A delivery path from sender → Agent Relay → recipient, as drawn over the graph. */
export type Flow = {
    id: string;
    path: string;
    /** Green once read, amber while waiting. */
    color: string;
    /** A live send: an aeroplane travels the path once. A waiting one is a faint path only. */
    moving: boolean;
    /** Read: the path fades out. */
    read: boolean;
};

const readColor = '#34d399';
const waitingColor = '#fbbf24';

/** Paths for live flights, resolving sessions when known and falling back to agents. */
export function createTrafficFlows(
    agents: Agent[],
    sessions: RelaySession[],
    flights: Flight[],
    size: Dimensions,
): Flow[] {
    const { center, positions } = layout(agents, sessions, size);
    return flights.flatMap((flight) => {
        const from = endpoint(positions, flight.senderAgent, flight.senderSession);
        const to = endpoint(positions, flight.recipientAgent, flight.recipientSession);
        if (!from || !to) return [];
        const read = flight.readAt !== undefined;
        return [
            {
                id: flight.id,
                path: pathVia(from, center, to),
                color: read ? readColor : waitingColor,
                moving: true,
                read,
            },
        ];
    });
}

/** Faint paths for recent deliveries still waiting that no live flight already draws. */
export function createWaitingFlows(
    agents: Agent[],
    sessions: RelaySession[],
    messages: RelayMessage[],
    live: Set<number>,
    size: Dimensions,
): Flow[] {
    const { center, positions } = layout(agents, sessions, size);
    return messages
        .slice(0, 8)
        .filter((message) => !live.has(message.id))
        .flatMap((message) => waitingPaths(message, positions, center));
}

/** One faint path per recipient that has not read the message. */
function waitingPaths(message: RelayMessage, positions: Map<string, Point>, center: Point): Flow[] {
    const from = endpoint(positions, message.senderId, message.senderSessionId ?? 0);
    return message.recipients
        .filter((recipient) => !recipient.acknowledged)
        .flatMap((recipient) => {
            const to = endpoint(positions, recipient.id, recipient.sessionId ?? 0);
            if (!from || !to) return [];
            const id = `waiting:${message.id}:${recipient.id}`;
            return [{ id, path: pathVia(from, center, to), color: waitingColor, moving: false, read: false }];
        });
}

/** The graph's center and node positions for this size. */
function layout(agents: Agent[], sessions: RelaySession[], size: Dimensions) {
    const { center, radius } = dimensions(size);
    return { center, positions: graphPositions(agents, sessions, center, radius * 0.82) };
}

/** A session's position when it is drawn, otherwise its agent's. */
function endpoint(positions: Map<string, Point>, agent: number, session: number): Point | undefined {
    return (session ? positions.get(sessionKey(session)) : undefined) ?? positions.get(agentKey(agent));
}

/** A path through the relay hub. */
function pathVia(from: Point, center: Point, to: Point): string {
    return `M ${from.x} ${from.y} L ${center.x} ${center.y} L ${to.x} ${to.y}`;
}
