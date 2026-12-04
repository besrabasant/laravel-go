import { Head, Link, usePoll } from '@inertiajs/react';

type Agent = {
    id: number;
    name: string;
    createdAt: string;
    pendingInboxCount: number;
};

type Conversation = {
    id: number;
    name: string;
    kind: string;
    members: string[];
};

type Message = {
    id: number;
    conversationId: number;
    sender: string;
    protocol: string;
    createdAt: string;
    pendingCount: number;
};

type Props = {
    dashboard: {
        agents: Agent[];
        conversations: Conversation[];
        messages: Message[];
    };
};

function formatDate(value: string) {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
}

export default function Index({ dashboard }: Props) {
    usePoll(5000);

    return (
        <main className="min-h-screen bg-[#101312] px-6 py-10 text-[#e7ece9] sm:px-10">
            <Head title="Relay dashboard" />
            <div className="mx-auto max-w-7xl">
                <header className="mb-10 flex flex-wrap items-center justify-between gap-4">
                    <div>
                        <p className="text-xs font-medium uppercase tracking-[0.2em] text-emerald-300">Local relay</p>
                        <h1 className="mt-2 text-3xl font-semibold tracking-tight">Message flow</h1>
                        <p className="mt-2 text-sm text-zinc-400">
                            Live metadata view. Message contents and keys are never displayed.
                        </p>
                    </div>
                    <Link
                        href="/"
                        className="rounded-lg border border-white/15 px-4 py-2 text-sm text-zinc-200 hover:bg-white/5"
                    >
                        Agent Relay home
                    </Link>
                </header>

                <section className="grid gap-6 lg:grid-cols-[0.8fr_1.2fr]">
                    <div className="space-y-6">
                        <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
                            <div className="mb-4 flex items-center justify-between">
                                <h2 className="text-lg font-semibold">Agents and inboxes</h2>
                                <span className="text-sm text-zinc-500">{dashboard.agents.length} agents</span>
                            </div>
                            {dashboard.agents.length === 0 ? (
                                <p className="rounded-xl border border-dashed border-white/10 p-5 text-sm text-zinc-500">
                                    No agents registered yet.
                                </p>
                            ) : (
                                <ul className="divide-y divide-white/10">
                                    {dashboard.agents.map((agent) => (
                                        <li
                                            key={agent.id}
                                            className="flex items-center justify-between gap-4 py-4 first:pt-0 last:pb-0"
                                        >
                                            <div>
                                                <p className="font-medium">{agent.name}</p>
                                                <p className="mt-1 text-xs text-zinc-500">Agent {agent.id}</p>
                                            </div>
                                            <span
                                                className={`rounded-full px-3 py-1 text-xs ${agent.pendingInboxCount ? 'bg-amber-300/10 text-amber-200' : 'bg-emerald-300/10 text-emerald-200'}`}
                                            >
                                                {agent.pendingInboxCount} pending
                                            </span>
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </section>

                        <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
                            <div className="mb-4 flex items-center justify-between">
                                <h2 className="text-lg font-semibold">Conversations</h2>
                                <span className="text-sm text-zinc-500">{dashboard.conversations.length} total</span>
                            </div>
                            {dashboard.conversations.length === 0 ? (
                                <p className="rounded-xl border border-dashed border-white/10 p-5 text-sm text-zinc-500">
                                    No conversations yet.
                                </p>
                            ) : (
                                <ul className="space-y-3">
                                    {dashboard.conversations.map((conversation) => (
                                        <li key={conversation.id} className="rounded-xl bg-black/20 p-4">
                                            <div className="flex items-center justify-between gap-3">
                                                <p className="font-medium">
                                                    {conversation.name || `Conversation ${conversation.id}`}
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
                    </div>

                    <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
                        <div className="mb-5 flex items-center justify-between">
                            <div>
                                <h2 className="text-lg font-semibold">Recent message flow</h2>
                                <p className="mt-1 text-sm text-zinc-500">
                                    Newest 50 messages · refreshes every 5 seconds
                                </p>
                            </div>
                            <span className="rounded-full bg-emerald-300/10 px-3 py-1 text-xs text-emerald-200">
                                metadata only
                            </span>
                        </div>
                        {dashboard.messages.length === 0 ? (
                            <p className="rounded-xl border border-dashed border-white/10 p-8 text-center text-sm text-zinc-500">
                                Messages will appear here when agents communicate.
                            </p>
                        ) : (
                            <ol className="space-y-3">
                                {dashboard.messages.map((message) => (
                                    <li
                                        key={message.id}
                                        className="relative rounded-xl border border-white/10 bg-black/20 p-4"
                                    >
                                        <div className="flex flex-wrap items-center justify-between gap-2">
                                            <div className="flex items-center gap-2">
                                                <span className="h-2 w-2 rounded-full bg-emerald-300" />
                                                <span className="font-medium">{message.sender}</span>
                                                <span className="text-zinc-500">→</span>
                                                <span className="text-sm text-zinc-300">
                                                    Conversation {message.conversationId}
                                                </span>
                                            </div>
                                            <time className="text-xs text-zinc-500">
                                                {formatDate(message.createdAt)}
                                            </time>
                                        </div>
                                        <div className="mt-3 flex items-center justify-between text-xs text-zinc-500">
                                            <span>
                                                Message {message.id} ·{' '}
                                                {message.protocol === 'mls-v1' ? 'MLS encrypted' : message.protocol}
                                            </span>
                                            <span>
                                                {message.pendingCount} pending{' '}
                                                {message.pendingCount === 1 ? 'delivery' : 'deliveries'}
                                            </span>
                                        </div>
                                    </li>
                                ))}
                            </ol>
                        )}
                    </section>
                </section>

                <footer className="mt-8 text-center text-xs text-zinc-600">
                    This local dashboard is unauthenticated and is not available in production mode.
                </footer>
            </div>
        </main>
    );
}
