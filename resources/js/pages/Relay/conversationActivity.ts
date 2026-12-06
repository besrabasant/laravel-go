// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { Conversation, RelayMessage } from './types';

/** Metadata-only summary for one conversation's most recent dashboard messages. */
export type ConversationActivity = {
    conversationId: number;
    title: string;
    participants: string[];
    messageCount: number;
    latestSender: string;
    latestAt: string;
    encrypted: boolean;
    pendingCount: number;
};

/** Group recent routes into readable summaries without exposing message IDs or plaintext. */
export function summarizeConversationActivity(
    conversations: Conversation[],
    messages: RelayMessage[],
): ConversationActivity[] {
    const conversationById = new Map(conversations.map((conversation) => [conversation.id, conversation]));
    return Array.from(groupMessagesByConversation(messages).entries())
        .map(([conversationId, entries]) =>
            createConversationActivity(conversationById.get(conversationId), conversationId, entries),
        )
        .sort((left, right) => Date.parse(right.latestAt) - Date.parse(left.latestAt));
}

/** Group message metadata by its internal conversation key. */
function groupMessagesByConversation(messages: RelayMessage[]): Map<number, RelayMessage[]> {
    return messages.reduce(
        (groups, message) => appendConversationMessage(groups, message),
        new Map<number, RelayMessage[]>(),
    );
}

/** Add one route to the mutable group map used only during summarization. */
function appendConversationMessage(
    groups: Map<number, RelayMessage[]>,
    message: RelayMessage,
): Map<number, RelayMessage[]> {
    const entries = groups.get(message.conversationId) ?? [];
    entries.push(message);
    groups.set(message.conversationId, entries);
    return groups;
}

/** Build one human-readable activity summary from metadata available to the relay. */
function createConversationActivity(
    conversation: Conversation | undefined,
    conversationId: number,
    messages: RelayMessage[],
): ConversationActivity {
    const latest = latestMessage(messages);
    const participants = conversationParticipants(conversation, messages);
    return {
        conversationId,
        title: conversationTitle(conversation, participants),
        participants,
        messageCount: messages.length,
        latestSender: latest.sender,
        latestAt: latest.createdAt,
        encrypted: messages.every((message) => message.protocol === 'mls-v1'),
        pendingCount: messages.reduce((count, message) => count + message.pendingCount, 0),
    };
}

/** Return the latest message by timestamp instead of relying on database row order. */
function latestMessage(messages: RelayMessage[]): RelayMessage {
    return messages.reduce((latest, message) =>
        Date.parse(message.createdAt) > Date.parse(latest.createdAt) ? message : latest,
    );
}

/** Include all known members and senders so summaries survive partial dashboard windows. */
function conversationParticipants(conversation: Conversation | undefined, messages: RelayMessage[]): string[] {
    return Array.from(new Set([...(conversation?.members ?? []), ...messages.map((message) => message.sender)])).sort();
}

/** Choose a named conversation title without exposing its numeric database ID. */
function conversationTitle(conversation: Conversation | undefined, participants: string[]): string {
    return (
        conversation?.name ||
        participants.join(' ↔ ') ||
        (conversation?.kind === 'room' ? 'Agent room' : 'Direct conversation')
    );
}
