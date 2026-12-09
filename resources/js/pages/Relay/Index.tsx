// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { Head, Link, usePoll } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { AgentPanels } from './AgentPanels';
import { AgentTopology } from './AgentTopology';
import { ConversationTranscript } from './ConversationTranscript';
import { DashboardOverlayCards } from './DashboardOverlayCards';
import { LiveCountsPanel } from './LiveCountsPanel';
import type { Flight } from './trafficFlights';
import type { RelayDashboard } from './types';
import { useLiveTraffic } from './useLiveTraffic';
import { useRelayCounts } from './useRelayCounts';

/**
 * Render the local relay monitoring page. Pending totals are pushed live over the counts stream;
 * the rest of the metadata still refreshes every five seconds.
 */
export default function Index({ dashboard }: { dashboard: RelayDashboard }) {
    usePoll(5000);
    const liveCounts = useRelayCounts();
    const traffic = useLiveTraffic(dashboard.sessions);
    return (
        <main className="min-h-screen bg-[#101312] px-6 py-10 text-[#e7ece9] sm:px-10">
            <Head title="Relay dashboard" />
            <div className="mx-auto max-w-7xl">
                <DashboardHeader pendingEnrollments={liveCounts.pendingEnrollments} />
                <LiveCountsPanel {...liveCounts} />
                <TopologySection
                    dashboard={dashboard}
                    trafficLive={traffic.connected}
                    flights={traffic.flights}
                    overlay={<DashboardOverlayCards dashboard={dashboard} liveCounts={liveCounts} />}
                />
                <div className="grid gap-6 lg:grid-cols-[0.8fr_1.2fr]">
                    <AgentPanels agents={dashboard.agents} conversations={dashboard.conversations} />
                    <ConversationTranscript conversations={dashboard.conversations} messages={dashboard.messages} />
                </div>
                <DashboardFooter />
            </div>
        </main>
    );
}

/** Explain the local dashboard's purpose and provide navigation back to the home page. */
function DashboardHeader({ pendingEnrollments }: { pendingEnrollments: number | null }) {
    return (
        <header className="mb-10 flex flex-wrap items-center justify-between gap-4">
            <div>
                <p className="text-xs font-medium uppercase tracking-[0.2em] text-emerald-300">Local relay</p>
                <h1 className="mt-2 text-3xl font-semibold tracking-tight">Message flow</h1>
                <p className="mt-2 text-sm text-zinc-400">Live view of agent exchange and delivery progress.</p>
            </div>
            <nav className="flex flex-wrap gap-3">
                <Link
                    href="/relay/enrollments"
                    className="rounded-lg border border-emerald-400/40 px-4 py-2 text-sm text-emerald-200 hover:bg-emerald-400/10"
                >
                    Agents asking to join
                    <WaitingBadge count={pendingEnrollments} />
                </Link>
                <Link
                    href="/"
                    className="rounded-lg border border-white/15 px-4 py-2 text-sm text-zinc-200 hover:bg-white/5"
                >
                    Agent Relay home
                </Link>
            </nav>
        </header>
    );
}

/** The live number of agents asking to join, shown only while it is above zero. */
function WaitingBadge({ count }: { count: number | null }) {
    if (!count) return null;
    return (
        <span
            className="ml-2 inline-flex min-w-5 justify-center rounded-full bg-amber-400 px-1.5 text-xs font-semibold text-black tabular-nums"
            aria-label={`${count} waiting`}
        >
            {count}
        </span>
    );
}

/** What the topology section draws: the polled dashboard and the live traffic. */
type TopologySectionProps = {
    dashboard: RelayDashboard;
    /** Cards shown over the graph in full screen. */
    overlay: ReactNode;
    /** Live sends and acknowledgements. */
    flights: Flight[];
    /** Whether the traffic stream is open. */
    trafficLive: boolean;
};

/** Render the relay-centered topology and its direction/status legend. */
function TopologySection({ dashboard, overlay, flights, trafficLive }: TopologySectionProps) {
    const onlineSessions = dashboard.sessions.filter((session) => session.online).length;
    return (
        <section className="mb-6 rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <div className="mb-2">
                <h2 className="text-lg font-semibold">Agent topology</h2>
                <p className="mt-1 text-sm text-zinc-500">
                    Each message travels once, live, from sender → Agent Relay → recipient as it is sent, and turns
                    green and fades when it is read. Faint amber paths are earlier messages still waiting.
                    <span className="ml-1 text-zinc-400">{trafficLive ? 'Live' : 'Reconnecting'}</span>
                </p>
                <p className="mt-1 text-xs text-zinc-500" aria-live="polite">
                    {onlineSessions} of {dashboard.sessions.length} recently registered sessions online · heartbeat
                    window 90 seconds
                </p>
            </div>
            <AgentTopology
                agents={dashboard.agents}
                sessions={dashboard.sessions}
                conversations={dashboard.conversations}
                messages={dashboard.messages}
                flights={flights}
                overlay={overlay}
                legend={<TopologyLegend />}
            />
            <TopologyLegend />
        </section>
    );
}

/** Explain the topology graph's node and delivery colors. */
function TopologyLegend() {
    const entries = [
        ['bg-emerald-400', 'Relay hub'],
        ['bg-indigo-400', 'Conversation'],
        ['bg-sky-400', 'Agent'],
        ['bg-green-400', 'Session online'],
        ['bg-slate-400', 'Session offline'],
        ['bg-amber-400', 'Pending inbox'],
        ['bg-amber-300', 'Message in transit or waiting'],
        ['bg-emerald-300', 'Message read'],
    ];
    return (
        <div className="flex flex-wrap justify-center gap-5 text-xs text-zinc-500">
            {entries.map(([color, label]) => (
                <span key={label}>
                    <i className={`mr-2 inline-block h-2 w-2 rounded-full ${color}`} />
                    {label}
                </span>
            ))}
        </div>
    );
}

/** Warn operators that this loopback dashboard is not a hosted, authenticated interface. */
function DashboardFooter() {
    return (
        <footer className="mt-8 text-center text-xs text-zinc-600">
            This local dashboard is unauthenticated and is not available in production mode.
        </footer>
    );
}
