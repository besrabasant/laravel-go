// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { Agent, PendingRequest, RelaySession } from './types';

/** One window (or agent) that pending work is waiting for, with how much waits there. */
export type PendingTarget = {
    /** Stable key for rendering. */
    key: string;
    /** Window name, for example "feed-manager-app", or "Any window". */
    window: string;
    /** Agent the window belongs to. */
    agent: string;
    /** Whether that window, or any window of the agent, is online. */
    online: boolean;
    /** Items waiting there. */
    count: number;
};

/** Group pending deliveries by the window they are addressed to, most waiting first. */
export function deliveryTargets(agents: Agent[], sessions: RelaySession[]): PendingTarget[] {
    const targets = new Map<string, PendingTarget>();
    for (const agent of agents) {
        for (const item of agent.inbox)
            addTo(targets, windowTarget(agent.id, agent.name, sessions, item.targetSessionId));
    }
    return sorted(targets);
}

/** Group pending session questions by the window whose user must answer them, most waiting first. */
export function requestTargets(requests: PendingRequest[], sessions: RelaySession[]): PendingTarget[] {
    const targets = new Map<string, PendingTarget>();
    for (const request of requests) {
        const agentId = sessionById(sessions, request.requesterSessionId)?.agentId ?? -1;
        addTo(targets, windowTarget(agentId, request.requester, sessions, request.requesterSessionId));
    }
    return sorted(targets);
}

/** The target for one item: its window when it names one, otherwise any window of the agent. */
function windowTarget(agentId: number, agent: string, sessions: RelaySession[], sessionId?: number): PendingTarget {
    if (sessionId === undefined) return anyWindow(agentId, agent, sessions);
    const session = sessionById(sessions, sessionId);
    const window = session ? session.name : 'A window not seen recently';
    return { key: `s${sessionId}`, window, agent, online: session?.online ?? false, count: 0 };
}

/** The target for items any of the agent's windows may take. */
function anyWindow(agentId: number, agent: string, sessions: RelaySession[]): PendingTarget {
    const online = sessions.some((session) => session.agentId === agentId && session.online);
    return { key: `a${agentId}-${agent}`, window: 'Any window', agent, online, count: 0 };
}

/** Count one more item for target. */
function addTo(targets: Map<string, PendingTarget>, target: PendingTarget): void {
    const existing = targets.get(target.key) ?? target;
    targets.set(target.key, { ...existing, count: existing.count + 1 });
}

/** Targets with the most waiting first. */
function sorted(targets: Map<string, PendingTarget>): PendingTarget[] {
    return [...targets.values()].sort((a, b) => b.count - a.count || a.window.localeCompare(b.window));
}

/** Find a session by id, if the dashboard knows it. */
function sessionById(sessions: RelaySession[], id?: number): RelaySession | undefined {
    return id === undefined ? undefined : sessions.find((session) => session.id === id);
}
