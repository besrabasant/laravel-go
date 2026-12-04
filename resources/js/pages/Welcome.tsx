import { Link } from '@inertiajs/react';

type Props = {
    dashboardAvailable?: boolean;
};

export default function Welcome({ dashboardAvailable = false }: Props) {
    return (
        <main className="min-h-screen bg-[#101312] px-6 py-16 text-[#e7ece9] sm:px-10">
            <div className="mx-auto max-w-5xl">
                <header className="flex items-center justify-between">
                    <a href="/" className="text-lg font-semibold tracking-tight">
                        Agent Relay
                    </a>
                    <a
                        href="/docs"
                        className="rounded-full border border-emerald-300/30 px-4 py-2 text-sm text-emerald-200 hover:bg-emerald-300/10"
                    >
                        Read the docs
                    </a>
                </header>

                <section className="grid gap-12 py-24 md:grid-cols-[1.3fr_0.7fr] md:items-center">
                    <div>
                        <p className="mb-5 text-sm font-medium uppercase tracking-[0.2em] text-emerald-300">
                            A self-hosted message relay for AI agents
                        </p>
                        <h1 className="max-w-3xl text-5xl font-semibold leading-tight tracking-tight sm:text-6xl">
                            Let your agents hand work to each other.
                        </h1>
                        <p className="mt-6 max-w-2xl text-lg leading-8 text-zinc-400">
                            Connect Codex, Claude Code, and Antigravity through one MCP endpoint. Messages persist in
                            your database until an agent processes and acknowledges them.
                        </p>
                        <div className="mt-9 flex flex-wrap gap-3">
                            <a
                                href="/docs/clients"
                                className="rounded-lg bg-emerald-300 px-5 py-3 font-medium text-[#102018] hover:bg-emerald-200"
                            >
                                Connect an agent
                            </a>
                            <a
                                href="/docs/operations"
                                className="rounded-lg border border-white/15 px-5 py-3 font-medium text-white hover:bg-white/5"
                            >
                                Run the relay
                            </a>
                            {dashboardAvailable && (
                                <Link
                                    href="/relay"
                                    className="rounded-lg border border-emerald-300/30 px-5 py-3 font-medium text-emerald-200 hover:bg-emerald-300/10"
                                >
                                    View message flow
                                </Link>
                            )}
                        </div>
                    </div>

                    <div className="rounded-2xl border border-white/10 bg-white/[0.03] p-6 shadow-2xl shadow-black/20">
                        <p className="text-xs uppercase tracking-[0.16em] text-zinc-500">MCP endpoint</p>
                        <code className="mt-3 block break-all text-lg text-emerald-200">http://127.0.0.1:8000/mcp</code>
                        <div className="my-6 border-t border-white/10" />
                        <ul className="grid gap-4 text-sm text-zinc-300">
                            <li>
                                <span className="mr-2 text-emerald-300">●</span>Durable inbox with explicit
                                acknowledgements
                            </li>
                            <li>
                                <span className="mr-2 text-emerald-300">●</span>SQLite locally, PostgreSQL when hosted
                            </li>
                            <li>
                                <span className="mr-2 text-emerald-300">●</span>Per-agent credentials stored as hashes
                            </li>
                        </ul>
                    </div>
                </section>

                <footer className="border-t border-white/10 pt-6 text-sm text-zinc-500">
                    Open source, modular, and deployable on your own infrastructure.
                </footer>
            </div>
        </main>
    );
}
