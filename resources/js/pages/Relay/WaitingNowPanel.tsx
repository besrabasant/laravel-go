// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { RelayCountsState } from './liveCounts';
import { LiveCountsPanel } from './LiveCountsPanel';
import { deliveryTargets, requestTargets } from './pendingTargets';
import type { RelayDashboard } from './types';

/** The live totals with the windows each one waits for, worked out from the dashboard metadata. */
export function WaitingNowPanel({
    dashboard,
    liveCounts,
}: {
    dashboard: RelayDashboard;
    liveCounts: RelayCountsState;
}) {
    return (
        <LiveCountsPanel
            {...liveCounts}
            deliveryTargets={deliveryTargets(dashboard.agents, dashboard.sessions)}
            requestTargets={requestTargets(dashboard.requests ?? [], dashboard.sessions)}
        />
    );
}
