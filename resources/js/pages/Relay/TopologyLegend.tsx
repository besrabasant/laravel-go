// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { aeroplanePath, graphIcons, type GraphIcon } from './graphIcons';

/** One legend entry: the icon or dot it shows, its colour, and its label. */
type LegendEntry = {
    mark: GraphIcon | 'dot' | 'plane';
    color: string;
    label: string;
};

const entries: LegendEntry[] = [
    { mark: 'dot', color: '#10b981', label: 'Relay hub' },
    { mark: 'conversation', color: '#6366f1', label: 'Conversation' },
    { mark: 'agent', color: '#38bdf8', label: 'Agent' },
    { mark: 'sessionOnline', color: '#4ade80', label: 'Session online' },
    { mark: 'sessionOffline', color: '#94a3b8', label: 'Session offline' },
    { mark: 'agent', color: '#f59e0b', label: 'Pending inbox' },
    { mark: 'plane', color: '#fcd34d', label: 'Message in transit or waiting' },
    { mark: 'plane', color: '#6ee7b7', label: 'Message read' },
];

/** Explain the topology graph's icons and delivery colours. */
export function TopologyLegend() {
    return (
        <div className="flex flex-wrap justify-center gap-5 text-xs text-zinc-500">
            {entries.map((entry) => (
                <span key={entry.label} className="inline-flex items-center">
                    <LegendMark entry={entry} />
                    {entry.label}
                </span>
            ))}
        </div>
    );
}

/** The small icon in front of a legend label, drawn with the same paths as the graph. */
function LegendMark({ entry }: { entry: LegendEntry }) {
    if (entry.mark === 'dot') {
        return <i className="mr-2 inline-block h-2.5 w-2.5 rounded-full" style={{ backgroundColor: entry.color }} />;
    }
    const [viewBox, path] =
        entry.mark === 'plane' ? ['-10 -8 20 16', aeroplanePath] : ['0 0 32 32', graphIcons[entry.mark]];
    return (
        <svg className="mr-2 h-3.5 w-3.5" viewBox={viewBox} aria-hidden="true">
            <path d={path} fill={entry.color} />
        </svg>
    );
}
