import { Head, Link, usePoll } from '@inertiajs/react';
import { GraphChart } from 'echarts/charts';
import * as echarts from 'echarts/core';
import { CanvasRenderer } from 'echarts/renderers';
import type { EChartsCoreOption } from 'echarts/core';
import ReactECharts from 'echarts-for-react/lib/core';
import { useEffect, useMemo, useRef, useState } from 'react';

echarts.use([GraphChart, CanvasRenderer]);

type Agent = {
    id: number;
    name: string;
    createdAt: string;
    pendingInboxCount: number;
    inbox: InboxItem[];
};

type InboxItem = {
    id: number;
    conversationId: number;
    sender: string;
    createdAt: string;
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

type TopologyNode = {
    id: string;
    name: string;
    x: number;
    y: number;
    symbolSize: number;
    itemStyle: { color: string; borderColor?: string; borderWidth?: number };
    label: { show: boolean; color: string; fontSize?: number; fontWeight?: 'bold' | 'normal' | number };
};

type TopologyEdge = {
    source: string;
    target: string;
    lineStyle?: { color: string; opacity?: number; width?: number };
};

function formatDate(value: string) {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
}

function AgentTopology({ agents, conversations }: Pick<Props['dashboard'], 'agents' | 'conversations'>) {
    const container = useRef<HTMLDivElement>(null);
    const [size, setSize] = useState({ width: 800, height: 430 });

    useEffect(() => {
        if (!container.current) return;

        const observer = new ResizeObserver(([entry]) => {
            setSize({ width: entry.contentRect.width, height: entry.contentRect.height });
        });
        observer.observe(container.current);
        return () => observer.disconnect();
    }, []);

    const option = useMemo<EChartsCoreOption>(() => {
        const centerX = size.width / 2;
        const centerY = size.height / 2;
        const radius = Math.min(size.width, size.height) * 0.36;
        const conversationRadius = radius * 0.55;
        const nodes: TopologyNode[] = [];
        const edges: TopologyEdge[] = [];

        nodes.push({
            id: 'relay',
            name: 'Agent Relay',
            x: centerX,
            y: centerY,
            symbolSize: 72,
            itemStyle: { color: '#10b981', borderColor: '#a7f3d0', borderWidth: 2 },
            label: { show: true, color: '#ecfdf5', fontWeight: 'bold' },
        });

        conversations.forEach((conversation, index) => {
            const angle = (2 * Math.PI * index) / Math.max(conversations.length, 1) - Math.PI / 2;
            const id = `conversation:${conversation.id}`;
            nodes.push({
                id,
                name: conversation.name || `Conversation ${conversation.id}`,
                x: centerX + Math.cos(angle) * conversationRadius,
                y: centerY + Math.sin(angle) * conversationRadius,
                symbolSize: 34,
                itemStyle: { color: '#6366f1', borderColor: '#c7d2fe', borderWidth: 1 },
                label: { show: true, color: '#c7d2fe', fontSize: 11 },
            });
            edges.push({ source: 'relay', target: id, lineStyle: { color: '#818cf8', opacity: 0.65, width: 2 } });
        });

        agents.forEach((agent, index) => {
            const angle = (2 * Math.PI * index) / Math.max(agents.length, 1) - Math.PI / 2;
            const id = `agent:${agent.id}`;
            nodes.push({
                id,
                name: agent.pendingInboxCount ? `${agent.name} · ${agent.pendingInboxCount} pending` : agent.name,
                x: centerX + Math.cos(angle) * radius,
                y: centerY + Math.sin(angle) * radius,
                symbolSize: 22,
                itemStyle: { color: agent.pendingInboxCount ? '#f59e0b' : '#38bdf8' },
                label: { show: true, color: '#dbeafe', fontSize: 11 },
            });

            conversations
                .filter((conversation) => conversation.members.includes(agent.name))
                .forEach((conversation) => {
                    edges.push({
                        source: `conversation:${conversation.id}`,
                        target: id,
                        lineStyle: { color: '#38bdf8', opacity: 0.5 },
                    });
                });
        });

        return {
            animationDuration: 300,
            tooltip: { show: false },
            series: [
                {
                    type: 'graph',
                    layout: 'none',
                    roam: true,
                    data: nodes,
                    edges,
                    lineStyle: { color: '#64748b', width: 1.5, curveness: 0.08 },
                    label: { position: 'bottom', distance: 8 },
                    emphasis: { focus: 'adjacency', lineStyle: { width: 3 } },
                },
            ],
        };
    }, [agents, conversations, size]);

    return (
        <div ref={container} className="h-[430px] w-full">
            <ReactECharts
                echarts={echarts}
                option={option}
                style={{ height: '100%', width: '100%' }}
                opts={{ renderer: 'canvas' }}
            />
        </div>
    );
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

                <section className="mb-6 rounded-2xl border border-white/10 bg-white/[0.03] p-5">
                    <div className="mb-2">
                        <h2 className="text-lg font-semibold">Agent topology</h2>
                        <p className="mt-1 text-sm text-zinc-500">
                            Every conversation routes through the Agent Relay hub. Drag to explore; scroll to zoom.
                        </p>
                    </div>
                    <AgentTopology agents={dashboard.agents} conversations={dashboard.conversations} />
                    <div className="flex flex-wrap justify-center gap-5 text-xs text-zinc-500">
                        <span>
                            <i className="mr-2 inline-block h-2 w-2 rounded-full bg-emerald-400" />
                            Relay hub
                        </span>
                        <span>
                            <i className="mr-2 inline-block h-2 w-2 rounded-full bg-indigo-400" />
                            Conversation
                        </span>
                        <span>
                            <i className="mr-2 inline-block h-2 w-2 rounded-full bg-sky-400" />
                            Agent
                        </span>
                        <span>
                            <i className="mr-2 inline-block h-2 w-2 rounded-full bg-amber-400" />
                            Agent with pending messages
                        </span>
                    </div>
                </section>

                <section className="grid gap-6 lg:grid-cols-[0.8fr_1.2fr]">
                    <div className="space-y-6">
                        <section className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
                            <div className="mb-4 flex items-center justify-between">
                                <h2 className="text-lg font-semibold">Agents and inboxes</h2>
                                <span className="text-sm text-zinc-500">{dashboard.agents.length} agents</span>
                            </div>
                            <p className="mb-4 text-xs text-zinc-500">
                                Pending messages show sender and delivery metadata only. The preview is capped at the
                                latest 100 messages across inboxes.
                            </p>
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
                                            {agent.inbox.map((message) => (
                                                <div
                                                    key={`${agent.id}:${message.id}`}
                                                    className="ml-3 border-l border-white/10 py-2 pl-4 text-xs text-zinc-500"
                                                >
                                                    <span className="text-zinc-300">{message.sender}</span>
                                                    <span> → Conversation {message.conversationId}</span>
                                                    <time className="mt-1 block">
                                                        Message {message.id} · {formatDate(message.createdAt)}
                                                    </time>
                                                </div>
                                            ))}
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
