// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { Head, Link, usePoll } from '@inertiajs/react';
import { EnrollmentRequestCard } from './EnrollmentRequestCard';
import type { EnrollingAgent, EnrollmentRequest } from './types';

/** One pending request as the relay sends it (snake case). */
type EnrollmentRequestProps = { id: string; agents: EnrollingAgent[]; created_at: string; expires_at: string };

/** Props of the enrollment page. */
type EnrollmentsProps = { requests: EnrollmentRequestProps[]; status: string | null };

/** The local page where the relay owner approves or rejects agents asking to join. */
export default function Enrollments({ requests, status }: EnrollmentsProps) {
    usePoll(5000);
    const rows: EnrollmentRequest[] = requests.map(toEnrollmentRequest);
    return (
        <main className="min-h-screen bg-[#101312] px-6 py-10 text-[#e7ece9] sm:px-10">
            <Head title="Agent requests" />
            <div className="mx-auto max-w-3xl">
                <EnrollmentsHeader />
                {status && (
                    <p className="mb-6 rounded-lg border border-emerald-400/30 bg-emerald-400/10 px-4 py-3 text-sm text-emerald-200">
                        {status}
                    </p>
                )}
                {rows.length === 0 ? (
                    <p className="text-sm text-zinc-500">
                        No agent is asking to join right now. This page updates by itself.
                    </p>
                ) : (
                    <ul className="space-y-4">
                        {rows.map((row) => (
                            <EnrollmentRequestCard key={row.id} request={row} />
                        ))}
                    </ul>
                )}
            </div>
        </main>
    );
}

/** Explain what approving means and link back to the dashboard. */
function EnrollmentsHeader() {
    return (
        <header className="mb-8 flex flex-wrap items-center justify-between gap-4">
            <div>
                <p className="text-xs font-medium uppercase tracking-[0.2em] text-emerald-300">Local relay</p>
                <h1 className="mt-2 text-3xl font-semibold tracking-tight">Agents asking to join</h1>
                <p className="mt-2 text-sm text-zinc-400">
                    Approve only agents you are setting up yourself. Type the code their setup shows you; a request
                    whose code you cannot see is not yours, so reject it.
                </p>
            </div>
            <Link
                href="/relay"
                className="rounded-lg border border-white/15 px-4 py-2 text-sm text-zinc-200 hover:bg-white/5"
            >
                Dashboard
            </Link>
        </header>
    );
}

/** Convert the relay's snake-case request to the page's shape. */
function toEnrollmentRequest(request: EnrollmentRequestProps): EnrollmentRequest {
    return { id: request.id, agents: request.agents, createdAt: request.created_at, expiresAt: request.expires_at };
}
