// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { RelayCountsState } from './liveCounts';

/** Show the live pending totals and whether they are currently being pushed. Renders only; the hook owns the stream. */
export function LiveCountsPanel({ pendingDeliveries, pendingRequests, connected }: RelayCountsState) {
    return (
        <section className="mb-6 rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <div className="mb-4 flex items-center justify-between">
                <h2 className="text-lg font-semibold">Waiting now</h2>
                <LiveIndicator connected={connected} />
            </div>
            <dl className="grid gap-3 sm:grid-cols-2">
                <CountTile
                    label="Pending deliveries"
                    hint="Messages not yet acknowledged, per recipient"
                    count={pendingDeliveries}
                />
                <CountTile
                    label="Pending requests"
                    hint="Session questions waiting for an answer"
                    count={pendingRequests}
                />
            </dl>
        </section>
    );
}

/** Label whether counts are live or the browser is reconnecting. */
function LiveIndicator({ connected }: { connected: boolean }) {
    const style = connected ? 'bg-emerald-300/10 text-emerald-200' : 'bg-amber-300/10 text-amber-200';
    const dot = connected ? 'bg-emerald-400' : 'bg-amber-400';
    return (
        <span className={`rounded-full px-3 py-1 text-xs ${style}`}>
            <i className={`mr-2 inline-block h-2 w-2 rounded-full ${dot}`} />
            {connected ? 'Live' : 'Reconnecting'}
        </span>
    );
}

/** One total with its meaning; a dash until the first snapshot arrives. */
function CountTile({ label, hint, count }: { label: string; hint: string; count: number | null }) {
    const style = count ? 'text-amber-200' : 'text-emerald-200';
    return (
        <div className="rounded-xl bg-black/20 p-4">
            <dt className="text-sm text-zinc-400">{label}</dt>
            <dd className={`mt-1 text-3xl font-semibold ${style}`}>{count ?? '—'}</dd>
            <dd className="mt-1 text-xs text-zinc-500">{hint}</dd>
        </div>
    );
}
