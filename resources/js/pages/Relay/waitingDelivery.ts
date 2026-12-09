// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { Agent, Conversation, InboxItem, RelaySession } from './types';

/** What the relay can say about one waiting delivery, without its content. */
export type WaitingDelivery = {
    /** Sender agent, with its window when known. */
    from: string;
    /** Conversation display name. */
    conversation: string;
    /** Plain reason the message is still unread. */
    reason: string;
    /** True when nothing will pick it up until a window comes back. */
    stuck: boolean;
    /** How long it has waited, for example "7 h". */
    age: string;
};

/** Describe a waiting delivery from relay metadata only. */
export function describeWaiting(
    item: InboxItem,
    recipient: Agent,
    sessions: RelaySession[],
    conversations: Conversation[],
    now: Date,
): WaitingDelivery {
    const { reason, stuck } = waitingReason(item, recipient, sessions);
    return {
        from: withWindow(item.sender, sessionById(sessions, item.senderSessionId)),
        conversation: conversationName(conversations, item.conversationId),
        reason,
        stuck,
        age: ageText(new Date(item.createdAt), now),
    };
}

/** Why the delivery is still waiting: its target window's state, or the agent's windows. */
function waitingReason(item: InboxItem, recipient: Agent, sessions: RelaySession[]) {
    if (item.targetSessionId === undefined) return anyWindowReason(recipient, sessions);
    const target = sessionById(sessions, item.targetSessionId);
    if (!target)
        return {
            reason: 'For a window that has not been seen recently',
            stuck: true,
        };
    if (!target.online)
        return {
            reason: `For the ${target.name} window, which is offline`,
            stuck: true,
        };
    return {
        reason: `For the ${target.name} window, online but not read yet`,
        stuck: false,
    };
}

/** Reason for a delivery any of the recipient's windows may take. */
function anyWindowReason(recipient: Agent, sessions: RelaySession[]) {
    const online = sessions.some((session) => session.agentId === recipient.id && session.online);
    if (online)
        return {
            reason: `For any ${recipient.name} window, not read yet`,
            stuck: false,
        };
    return {
        reason: `For any ${recipient.name} window, and none is online`,
        stuck: true,
    };
}

/** Find a session by id, if the dashboard knows it. */
function sessionById(sessions: RelaySession[], id?: number): RelaySession | undefined {
    return id === undefined ? undefined : sessions.find((session) => session.id === id);
}

/** Agent name followed by its window name, when known. */
function withWindow(agent: string, session?: RelaySession): string {
    return session ? `${agent} (${session.name})` : agent;
}

/** Conversation display name, as the topology shows it. */
function conversationName(conversations: Conversation[], id: number): string {
    const conversation = conversations.find((item) => item.id === id);
    if (!conversation) return 'an earlier conversation';
    return conversation.name || conversation.members.join(' ↔ ') || 'Agent conversation';
}

/** Short waiting time: minutes, hours or days. */
function ageText(sent: Date, now: Date): string {
    const minutes = Math.max(0, Math.round((now.getTime() - sent.getTime()) / 60000));
    if (minutes < 60) return `${minutes} min`;
    if (minutes < 48 * 60) return `${Math.round(minutes / 60)} h`;
    return `${Math.round(minutes / 1440)} d`;
}
