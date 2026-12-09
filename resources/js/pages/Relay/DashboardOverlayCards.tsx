// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { AgentPanels } from './AgentPanels';
import { ConversationTranscript } from './ConversationTranscript';
import type { RelayCountsState } from './liveCounts';
import type { RelayDashboard } from './types';
import { WaitingNowPanel } from './WaitingNowPanel';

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
            <WaitingNowPanel dashboard={dashboard} liveCounts={liveCounts} />
            <AgentPanels
                agents={dashboard.agents}
                sessions={dashboard.sessions}
                conversations={dashboard.conversations}
            />
            <ConversationTranscript conversations={dashboard.conversations} messages={dashboard.messages} />
        </>
    );
}
