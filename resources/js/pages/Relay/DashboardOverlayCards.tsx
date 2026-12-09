// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { AgentPanels } from './AgentPanels';
import { ConversationTranscript } from './ConversationTranscript';
import type { RelayCountsState } from './liveCounts';
import { LiveCountsPanel } from './LiveCountsPanel';
import type { RelayDashboard } from './types';

/** The dashboard's other cards, stacked for the overlay on the full screen graph. */
export function DashboardOverlayCards({
    dashboard,
    liveCounts,
}: {
    dashboard: RelayDashboard;
    liveCounts: RelayCountsState;
}) {
    return (
        <>
            <LiveCountsPanel {...liveCounts} />
            <AgentPanels
                agents={dashboard.agents}
                sessions={dashboard.sessions}
                conversations={dashboard.conversations}
            />
            <ConversationTranscript conversations={dashboard.conversations} messages={dashboard.messages} />
        </>
    );
}
