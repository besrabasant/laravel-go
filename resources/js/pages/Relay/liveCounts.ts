// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** The two totals the relay pushes on its counts stream; nothing else is sent. */
export type RelayCounts = {
    /** Unacknowledged deliveries: one per message and recipient. */
    pendingDeliveries: number;
    /** Session requests still waiting for an answer and not expired. */
    pendingRequests: number;
};

/** What the dashboard shows: the latest counts, or null before the first snapshot, and the stream state. */
export type RelayCountsState = {
    /** Latest unacknowledged delivery total, or null until the first event. */
    pendingDeliveries: number | null;
    /** Latest pending request total, or null until the first event. */
    pendingRequests: number | null;
    /** Whether the stream is open; false while the browser reconnects. */
    connected: boolean;
};

/** State before the stream has opened. */
export const initialRelayCountsState: RelayCountsState = {
    pendingDeliveries: null,
    pendingRequests: null,
    connected: false,
};

/** Parse one `counts` event's data, returning null for anything that is not two non-negative integers. */
export function parseRelayCounts(data: string): RelayCounts | null {
    try {
        const value: unknown = JSON.parse(data);
        if (!isRecord(value) || !isCount(value.pendingDeliveries) || !isCount(value.pendingRequests)) {
            return null;
        }
        return { pendingDeliveries: value.pendingDeliveries, pendingRequests: value.pendingRequests };
    } catch {
        return null;
    }
}

/** Narrow a parsed JSON value to an object. */
function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null;
}

/** Accept only a non-negative integer total. */
function isCount(value: unknown): value is number {
    return Number.isInteger(value) && (value as number) >= 0;
}
