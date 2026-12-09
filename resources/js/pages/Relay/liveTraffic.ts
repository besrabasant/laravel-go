// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { isCount, isRecord } from './jsonGuards';

/** A message the relay has just stored; numbers only, zero meaning none. */
export type RoutedTraffic = {
    messageId: number;
    conversationId: number;
    senderAgent: number;
    senderSession: number;
    /** The one recipient session that may claim the message, or zero. */
    targetSession: number;
    /** Agents given a delivery receipt. */
    recipients: number[];
};

/** An agent, optionally through one of its sessions, acknowledging a message. */
export type AcknowledgedTraffic = { messageId: number; agent: number; session: number };

/** Parse a `routed` event's data, returning null unless every field is a non-negative integer. */
export function parseRoutedTraffic(data: string): RoutedTraffic | null {
    const value = parseJson(data);
    return isRecord(value) ? routedFrom(value) : null;
}

/** Parse an `acknowledged` event's data, returning null unless every field is a non-negative integer. */
export function parseAcknowledgedTraffic(data: string): AcknowledgedTraffic | null {
    const value = parseJson(data);
    if (!isRecord(value)) return null;
    const { messageId, agent, session } = value;
    if (!isCount(messageId) || !isCount(agent) || !isCount(session)) return null;
    return { messageId, agent, session };
}

/** The routed fields of a parsed event, or null when one is missing or not a count. */
function routedFrom(value: Record<string, unknown>): RoutedTraffic | null {
    const { messageId, conversationId, senderAgent, senderSession, targetSession, recipients } = value;
    if (!isCount(messageId) || !isCount(conversationId) || !isCount(senderAgent)) return null;
    if (!isCount(senderSession) || !isCount(targetSession) || !isCountList(recipients)) return null;
    return { messageId, conversationId, senderAgent, senderSession, targetSession, recipients };
}

/** Accept only a list of non-negative integers. */
function isCountList(value: unknown): value is number[] {
    return Array.isArray(value) && value.every(isCount);
}

/** Parse JSON, returning undefined for malformed text. */
function parseJson(data: string): unknown {
    try {
        return JSON.parse(data);
    } catch {
        return undefined;
    }
}
