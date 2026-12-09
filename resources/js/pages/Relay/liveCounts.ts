// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** The totals the relay pushes on its counts stream; nothing else is sent. */
export type RelayCounts = {
    /** Unacknowledged deliveries: one per message and recipient. */
    pendingDeliveries: number;
    /** Session requests still waiting for an answer and not expired. */
    pendingRequests: number;
    /** Agents asking to join whose request has not expired. */
    pendingEnrollments: number;
};

/** What the dashboard shows: the latest counts, or null before the first snapshot, and the stream state. */
export type RelayCountsState = {
    /** Latest unacknowledged delivery total, or null until the first event. */
    pendingDeliveries: number | null;
    /** Latest pending request total, or null until the first event. */
    pendingRequests: number | null;
    /** Latest total of agents asking to join, or null until the first event. */
    pendingEnrollments: number | null;
    /** Whether the stream is open; false while the browser reconnects. */
    connected: boolean;
};

/** State before the stream has opened. */
export const initialRelayCountsState: RelayCountsState = {
    pendingDeliveries: null,
    pendingRequests: null,
    pendingEnrollments: null,
    connected: false,
};

/** Parse one `counts` event's data, returning null unless every total is a non-negative integer. */
export function parseRelayCounts(data: string): RelayCounts | null {
    try {
        return countsFrom(JSON.parse(data));
    } catch {
        return null;
    }
}

/** The three totals of a parsed event, or null when one is missing or not a count. */
function countsFrom(value: unknown): RelayCounts | null {
    if (!isRecord(value)) return null;
    const { pendingDeliveries, pendingRequests, pendingEnrollments } = value;
    if (!isCount(pendingDeliveries) || !isCount(pendingRequests) || !isCount(pendingEnrollments)) return null;
    return { pendingDeliveries, pendingRequests, pendingEnrollments };
}

/** Narrow a parsed JSON value to an object. */
function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null;
}

/** Accept only a non-negative integer total. */
function isCount(value: unknown): value is number {
    return Number.isInteger(value) && (value as number) >= 0;
}
