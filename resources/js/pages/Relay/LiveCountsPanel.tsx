// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { RelayCountsState } from './liveCounts';
import type { PendingTarget } from './pendingTargets';

/** The live totals plus the windows each one is waiting for. */
type LiveCountsPanelProps = RelayCountsState & { deliveryTargets: PendingTarget[]; requestTargets: PendingTarget[] };

/** Show the live pending totals, the windows they wait for, and whether totals are being pushed. Renders only. */
export function LiveCountsPanel(props: LiveCountsPanelProps) {
    const { pendingDeliveries, pendingRequests, connected, deliveryTargets, requestTargets } = props;
    return (
        <section className="mb-6 rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <div className="mb-4 flex items-center justify-between">
                <h2 className="text-lg font-semibold">Waiting now</h2>
                <LiveIndicator connected={connected} />
            </div>
            <dl className="grid gap-3 sm:grid-cols-2">
                <CountTile
                    label="Pending deliveries"
                    hint="Messages not yet acknowledged, by the window they are for"
                    count={pendingDeliveries}
                    targets={deliveryTargets}
                />
                <CountTile
                    label="Pending requests"
                    hint="Questions waiting for an answer, by the window whose user must answer"
                    count={pendingRequests}
                    targets={requestTargets}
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

/** Props of one total tile. */
type CountTileProps = { label: string; hint: string; count: number | null; targets: PendingTarget[] };

/** One total with its meaning and the windows it waits for; a dash until the first snapshot arrives. */
function CountTile({ label, hint, count, targets }: CountTileProps) {
    const style = count ? 'text-amber-200' : 'text-emerald-200';
    return (
        <div className="rounded-xl bg-black/20 p-4">
            <dt className="text-sm text-zinc-400">{label}</dt>
            <dd className={`mt-1 text-3xl font-semibold ${style}`}>{count ?? '—'}</dd>
            <dd className="mt-1 text-xs text-zinc-500">{hint}</dd>
            {count ? <TargetList targets={targets} /> : null}
        </div>
    );
}

/** The windows a total waits for, each with its count and whether it is online. */
function TargetList({ targets }: { targets: PendingTarget[] }) {
    return (
        <dd className="mt-3 space-y-2 text-sm">
            {targets.map((target) => (
                <div key={target.key} className="flex items-center gap-2">
                    <i className={`h-2 w-2 rounded-full ${target.online ? 'bg-emerald-400' : 'bg-zinc-600'}`} />
                    <span className="min-w-0 flex-1">
                        <span className="block truncate text-zinc-200">{target.window}</span>
                        <span className="block truncate text-xs text-zinc-500">{target.agent}</span>
                    </span>
                    <span className="text-xs text-zinc-500">{target.online ? 'online' : 'offline'}</span>
                    <span className="w-6 text-right font-semibold text-amber-200">{target.count}</span>
                </div>
            ))}
        </dd>
    );
}
