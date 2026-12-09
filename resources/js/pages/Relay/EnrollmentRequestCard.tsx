// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { formatRelayDate } from './formatDate';
import type { EnrollmentRequest } from './types';
import { useEnrollmentDecision } from './useEnrollmentDecision';

/** One pending request, possibly several agents set up together, with a code box that must match the setup screen. */
export function EnrollmentRequestCard({ request }: { request: EnrollmentRequest }) {
    const decision = useEnrollmentDecision(request.id);
    return (
        <li className="rounded-2xl border border-white/10 bg-white/[0.03] p-5">
            <ul className="space-y-1">
                {request.agents.map((agent) => (
                    <li key={agent.name + agent.client} className="flex flex-wrap items-baseline justify-between gap-2">
                        <span className="text-lg font-semibold">{agent.name}</span>
                        <span className="text-sm text-zinc-400">{clientLabel(agent.client)}</span>
                    </li>
                ))}
            </ul>
            <p className="mt-1 text-xs text-zinc-500">
                Asked {formatRelayDate(request.createdAt)} · expires {formatRelayDate(request.expiresAt)}
            </p>
            <form onSubmit={decision.approve} className="mt-4 flex flex-wrap items-end gap-3">
                <label className="flex flex-col gap-1 text-sm text-zinc-300">
                    Code shown by the setup
                    <input
                        value={decision.code}
                        onChange={(event) => decision.setCode(event.target.value)}
                        autoComplete="off"
                        spellCheck={false}
                        placeholder="ABCD-EFGH"
                        className="w-40 rounded-lg border border-white/15 bg-black/30 px-3 py-2 font-mono uppercase tracking-widest text-zinc-100"
                    />
                </label>
                <button
                    type="submit"
                    disabled={!decision.canApprove || decision.busy}
                    className="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-medium text-black disabled:opacity-40"
                >
                    Approve
                </button>
                <button
                    type="button"
                    onClick={decision.reject}
                    disabled={decision.busy}
                    className="rounded-lg border border-white/15 px-4 py-2 text-sm text-zinc-200 hover:bg-white/5 disabled:opacity-40"
                >
                    Reject
                </button>
            </form>
            {decision.error && <p className="mt-2 text-sm text-red-300">{decision.error}</p>}
        </li>
    );
}

/** The client's product name. */
function clientLabel(client: string): string {
    return { claude: 'Claude Code', codex: 'Codex', antigravity: 'Antigravity' }[client] ?? client;
}
