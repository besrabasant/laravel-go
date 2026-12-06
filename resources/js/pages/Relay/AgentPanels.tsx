// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { formatRelayDate } from './formatDate';
import type { Agent, Conversation } from './types';

/** Show registered agents, pending inbox metadata, and named conversation membership. */
export function AgentPanels({ agents, conversations }: { agents: Agent[]; conversations: Conversation[] }) {
    return (
        <div className="space-y-6">
            <AgentInboxPanel agents={agents} />
            <ConversationDirectory conversations={conversations} />
        </div>
    );
}

/** Render pending deliveries without displaying database identifiers or message content. */
function AgentInboxPanel({ agents }: { agents: Agent[] }) {
    return (
        <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <div className="mb-4 flex items-center justify-between">
                <h2 className="text-lg font-semibold">Agents and inboxes</h2>
                <span className="text-sm text-zinc-500">{agents.length} agents</span>
            </div>
            <p className="mb-4 text-xs text-zinc-500">
                Inbox previews show sender and delivery metadata only, capped at the latest 100 pending deliveries.
            </p>
            {agents.length === 0 ? (
                <EmptyNotice>No agents registered yet.</EmptyNotice>
            ) : (
                <ul className="divide-y divide-white/10">
                    {agents.map((agent) => (
                        <AgentInbox key={agent.id} agent={agent} />
                    ))}
                </ul>
            )}
        </section>
    );
}

/** Render one agent and its pending delivery summaries. */
function AgentInbox({ agent }: { agent: Agent }) {
    return (
        <li className="py-4 first:pt-0 last:pb-0">
            <div className="flex items-center justify-between gap-4">
                <p className="font-medium">{agent.name}</p>
                <PendingBadge count={agent.pendingInboxCount} />
            </div>
            {agent.inbox.map((item) => (
                <div
                    key={`${agent.id}:${item.id}`}
                    className="ml-3 mt-3 border-l border-white/10 py-1 pl-4 text-xs text-zinc-500"
                >
                    <span className="text-zinc-300">{item.sender} sent an encrypted message</span>
                    <time className="mt-1 block">{formatRelayDate(item.createdAt)}</time>
                </div>
            ))}
        </li>
    );
}

/** Display delivery backlog using a readable status label. */
function PendingBadge({ count }: { count: number }) {
    const style = count ? 'bg-amber-300/10 text-amber-200' : 'bg-emerald-300/10 text-emerald-200';
    return <span className={`rounded-full px-3 py-1 text-xs ${style}`}>{count} pending</span>;
}

/** List conversations by human-readable names and participating agents. */
function ConversationDirectory({ conversations }: { conversations: Conversation[] }) {
    return (
        <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <div className="mb-4 flex items-center justify-between">
                <h2 className="text-lg font-semibold">Conversations</h2>
                <span className="text-sm text-zinc-500">{conversations.length} total</span>
            </div>
            {conversations.length === 0 ? (
                <EmptyNotice>No conversations yet.</EmptyNotice>
            ) : (
                <ul className="space-y-3">
                    {conversations.map((conversation) => (
                        <li key={conversation.id} className="rounded-xl bg-black/20 p-4">
                            <div className="flex items-center justify-between gap-3">
                                <p className="font-medium">
                                    {conversation.name || conversation.members.join(' ↔ ') || 'Agent conversation'}
                                </p>
                                <span className="text-xs uppercase tracking-wide text-zinc-500">
                                    {conversation.kind}
                                </span>
                            </div>
                            <p className="mt-2 text-sm text-zinc-400">
                                {conversation.members.join(' · ') || 'No members'}
                            </p>
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}

/** Give empty sections a consistent unobtrusive placeholder. */
function EmptyNotice({ children }: { children: string }) {
    return <p className="rounded-xl border border-dashed border-white/10 p-5 text-sm text-zinc-500">{children}</p>;
}
