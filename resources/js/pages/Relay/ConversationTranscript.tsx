// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { summarizeConversationActivity } from './conversationActivity';
import { formatRelayDate } from './formatDate';
import type { Conversation, RelayMessage } from './types';

/** Present metadata-only summaries of recent agent exchanges without exposing IDs or plaintext. */
export function ConversationTranscript({
    conversations,
    messages,
}: {
    conversations: Conversation[];
    messages: RelayMessage[];
}) {
    const activities = summarizeConversationActivity(conversations, messages);
    return (
        <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <div className="mb-5 flex items-center justify-between gap-3">
                <div>
                    <h2 className="text-lg font-semibold">Agent conversation transcript</h2>
                    <p className="mt-1 text-sm text-zinc-500">
                        Recent exchanges summarized from encrypted routing metadata
                    </p>
                </div>
                <span className="rounded-full bg-emerald-300/10 px-3 py-1 text-xs text-emerald-200">metadata only</span>
            </div>
            <p className="mb-4 text-xs text-zinc-500">
                The relay cannot read message text. Content stays end-to-end encrypted; summaries describe participants,
                message counts, and delivery status.
            </p>
            {activities.length === 0 ? (
                <EmptyTranscript />
            ) : (
                <ol className="space-y-3">
                    {activities.map((activity) => (
                        <li key={activity.conversationId} className="rounded-xl border border-white/10 bg-black/20 p-4">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <p className="font-medium">{activity.title}</p>
                                <time className="text-xs text-zinc-500">{formatRelayDate(activity.latestAt)}</time>
                            </div>
                            <p className="mt-2 text-sm text-zinc-300">
                                {exchangeSummary(
                                    activity.participants,
                                    activity.messageCount,
                                    activity.latestSender,
                                    activity.encrypted,
                                )}
                            </p>
                            <div className="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-zinc-500">
                                <span>
                                    {activity.encrypted ? 'End-to-end encrypted' : 'Encryption status unavailable'}
                                </span>
                                <span>{deliverySummary(activity.pendingCount)}</span>
                            </div>
                        </li>
                    ))}
                </ol>
            )}
        </section>
    );
}

/** Describe the recent exchange while remaining explicit about its metadata-only source. */
function exchangeSummary(participants: string[], count: number, sender: string, encrypted: boolean): string {
    const group =
        participants.length > 2
            ? `${participants.slice(0, -1).join(', ')} and ${participants.at(-1)}`
            : participants.join(' and ');
    const security = encrypted ? ' encrypted' : '';
    return `${group || 'Agents'} exchanged ${count}${security} ${count === 1 ? 'message' : 'messages'}. Latest message sent by ${sender}.`;
}

/** Express the sum of outstanding recipient acknowledgements in conversational language. */
function deliverySummary(pending: number): string {
    return pending
        ? `${pending} delivery ${pending === 1 ? 'is' : 'are'} awaiting acknowledgement`
        : 'All deliveries acknowledged';
}

/** Render the first-run transcript state. */
function EmptyTranscript() {
    return (
        <p className="rounded-xl border border-dashed border-white/10 p-8 text-center text-sm text-zinc-500">
            Conversation summaries will appear when agents exchange messages.
        </p>
    );
}
