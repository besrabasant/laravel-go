// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { AcknowledgedTraffic, RoutedTraffic } from './liveTraffic';

/** One live delivery from a sender to one recipient, as the graph draws it; zero sessions mean the agent. */
export type Flight = {
    /** Stable key: message, recipient agent. */
    id: string;
    messageId: number;
    senderAgent: number;
    senderSession: number;
    recipientAgent: number;
    recipientSession: number;
    /** When the page heard about the send, in milliseconds. */
    sentAt: number;
    /** When the recipient acknowledged it, or undefined while it waits. */
    readAt?: number;
};

/** How long flights stay on the graph, and how many at most. */
export const flightLimits = { max: 40, readVisibleMs: 4000, waitingVisibleMs: 120_000 };

/** Finds which agent owns a session, or undefined for an unknown one. */
export type SessionOwner = (sessionId: number) => number | undefined;

/** Add one flight per recipient of a send; the target session applies only to the agent that owns it. */
export function addRouted(flights: Flight[], event: RoutedTraffic, ownerOf: SessionOwner, now: number): Flight[] {
    const added = event.recipients.map((recipient) => ({
        id: `${event.messageId}:${recipient}`,
        messageId: event.messageId,
        senderAgent: event.senderAgent,
        senderSession: event.senderSession,
        recipientAgent: recipient,
        recipientSession: ownerOf(event.targetSession) === recipient ? event.targetSession : 0,
        sentAt: now,
    }));
    return [...flights, ...added].slice(-flightLimits.max);
}

/** Mark the recipient's flight read, moving it to the session that read it when the send named none. */
export function markRead(flights: Flight[], event: AcknowledgedTraffic, now: number): Flight[] {
    return flights.map((flight) =>
        flight.messageId === event.messageId && flight.recipientAgent === event.agent && !flight.readAt
            ? { ...flight, recipientSession: flight.recipientSession || event.session, readAt: now }
            : flight,
    );
}

/** Drop flights read a few seconds ago, and those still waiting after two minutes. */
export function pruneFlights(flights: Flight[], now: number): Flight[] {
    const kept = flights.filter((flight) =>
        flight.readAt
            ? now - flight.readAt < flightLimits.readVisibleMs
            : now - flight.sentAt < flightLimits.waitingVisibleMs,
    );
    return kept.length === flights.length ? flights : kept;
}
