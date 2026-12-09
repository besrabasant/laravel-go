// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { EChartsCoreOption } from 'echarts/core';
import { chartSymbol } from './graphIcons';
import { fanAround, sideToward, spokeLabel } from './sessionFan';
import type { Agent, Conversation, RelaySession } from './types';

/** Coordinate used by layout and delivery paths. */
export type Point = { x: number; y: number };
/** Current graph viewport size. */
export type Dimensions = { width: number; height: number };
/** ECharts node shape for this graph. */
type GraphNode = {
    id: string;
    name: string;
    x: number;
    y: number;
    value?: string;
    /** An icon from graphIcons; the relay hub keeps the default circle. */
    symbol?: string;
    symbolKeepAspect?: boolean;
    symbolSize: number;
    itemStyle: Record<string, string | number>;
    label: Record<string, string | number | boolean | number[] | undefined>;
};
/** Build the graph from registered agents, provider sessions, and conversations. */
export function createTopologyOption(
    agents: Agent[],
    sessions: RelaySession[],
    conversations: Conversation[],
    size: Dimensions,
): EChartsCoreOption {
    const { center, radius } = dimensions(size);
    const nodes = [
        relayNode(center),
        ...conversationNodes(conversations, center, radius * 0.5),
        ...agentNodes(agents, center, radius * 0.82),
        ...sessionNodes(agents, sessions, center, radius * 0.82),
    ];
    const edges = [...conversationEdges(conversations, agents), ...sessionEdges(sessions)];
    return {
        animationDuration: 300,
        tooltip: { show: true, formatter: '{b}<br/>{c}' },
        series: [
            {
                type: 'graph',
                layout: 'none',
                roam: false,
                data: nodes,
                edges,
                lineStyle: { color: '#64748b', width: 1.5, curveness: 0.08 },
                label: { position: 'bottom', distance: 7 },
                emphasis: { focus: 'adjacency', lineStyle: { width: 3 } },
            },
        ],
    };
}

/** Derive a centered orbit from the current graph viewport. */
export function dimensions(size: Dimensions): { center: Point; radius: number } {
    return { center: { x: size.width / 2, y: size.height / 2 }, radius: Math.min(size.width, size.height) * 0.36 };
}

/** Create the central relay node. */
function relayNode(center: Point): GraphNode {
    return {
        id: 'relay',
        name: 'Agent Relay',
        ...center,
        symbolSize: 72,
        itemStyle: { color: '#10b981', borderColor: '#a7f3d0', borderWidth: 2 },
        label: { show: true, color: '#ecfdf5', fontWeight: 'bold' },
    };
}

/** Place conversations on an inner orbit. */
function conversationNodes(conversations: Conversation[], center: Point, radius: number): GraphNode[] {
    return conversations.map((item, index) => ({
        id: `conversation:${item.id}`,
        name: item.name || item.members.join(' ↔ ') || 'Agent conversation',
        ...orbit(index, conversations.length, center, radius),
        symbol: chartSymbol('conversation'),
        symbolKeepAspect: true,
        symbolSize: 34,
        itemStyle: { color: '#6366f1', borderColor: '#c7d2fe', borderWidth: 1 },
        label: { show: true, color: '#c7d2fe', fontSize: 11 },
    }));
}

/** Place agents on the outer orbit and flag pending inboxes. */
function agentNodes(agents: Agent[], center: Point, radius: number): GraphNode[] {
    return agents.map((agent, index) => {
        const point = orbit(index, agents.length, center, radius);
        return {
            id: agentKey(agent.id),
            name: agent.pendingInboxCount ? `${agent.name} · ${agent.pendingInboxCount} pending` : agent.name,
            ...point,
            symbol: chartSymbol('agent'),
            symbolKeepAspect: true,
            symbolSize: 28,
            itemStyle: { color: agent.pendingInboxCount ? '#f59e0b' : '#38bdf8' },
            label: {
                show: true,
                color: '#dbeafe',
                fontSize: 11,
                position: sideToward(point, center),
                // Lines may pass behind the name; a backing keeps it readable.
                backgroundColor: 'rgba(16, 19, 18, 0.85)',
                padding: [2, 4],
                borderRadius: 3,
            },
        };
    });
}

/** Attach provider sessions to their agent and show heartbeat state. */
function sessionNodes(agents: Agent[], sessions: RelaySession[], center: Point, radius: number): GraphNode[] {
    const positions = graphPositions(agents, sessions, center, radius);
    return sessions.map((session) => {
        const point = positions.get(sessionKey(session.id)) ?? center;
        const parent = positions.get(agentKey(session.agentId)) ?? center;
        return {
            id: sessionKey(session.id),
            name: session.name || `${session.client} session`,
            value: `${session.client} · ${session.online ? 'online' : 'offline'}`,
            ...point,
            symbol: chartSymbol(session.online ? 'sessionOnline' : 'sessionOffline'),
            symbolKeepAspect: true,
            symbolSize: 18,
            itemStyle: {
                color: session.online ? '#4ade80' : '#94a3b8',
                borderColor: session.online ? '#bbf7d0' : '#cbd5e1',
                borderWidth: 1,
            },
            label: {
                show: true,
                color: session.online ? '#bbf7d0' : '#cbd5e1',
                fontSize: 9,
                distance: 5,
                // Long names end in an ellipsis; the tooltip shows them in full.
                width: 100,
                overflow: 'truncate',
                ...spokeLabel(parent, point),
            },
        };
    });
}

/** Link each conversation to its members through the relay hub. */
function conversationEdges(conversations: Conversation[], agents: Agent[]) {
    return conversations.flatMap((conversation) => [
        {
            source: 'relay',
            target: `conversation:${conversation.id}`,
            lineStyle: { color: '#818cf8', opacity: 0.65, width: 2 },
        },
        ...agents
            .filter((agent) => conversation.members.includes(agent.name))
            .map((agent) => ({
                source: `conversation:${conversation.id}`,
                target: agentKey(agent.id),
                lineStyle: { color: '#38bdf8', opacity: 0.5 },
            })),
    ]);
}

/** Link each registered session to its owning agent. */
function sessionEdges(sessions: RelaySession[]) {
    return sessions.map((session) => ({
        source: agentKey(session.agentId),
        target: sessionKey(session.id),
        lineStyle: {
            color: session.online ? '#4ade80' : '#64748b',
            opacity: 0.7,
            type: session.online ? 'solid' : 'dashed',
        },
    }));
}

/** Build stable coordinates used by nodes and animated message paths. */
export function graphPositions(
    agents: Agent[],
    sessions: RelaySession[],
    center: Point,
    radius: number,
): Map<string, Point> {
    const positions = new Map<string, Point>();
    const byAgent = new Map<number, RelaySession[]>();
    agents.forEach((agent, index) => positions.set(agentKey(agent.id), orbit(index, agents.length, center, radius)));
    sessions.forEach((session) => {
        const group = byAgent.get(session.agentId) ?? [];
        group.push(session);
        byAgent.set(session.agentId, group);
    });
    byAgent.forEach((group, agentID) =>
        addSessionPositions(positions, group, positions.get(agentKey(agentID)) ?? center, center),
    );
    return positions;
}

/** Fan one provider's sessions out from its agent node, away from the relay. */
function addSessionPositions(
    positions: Map<string, Point>,
    sessions: RelaySession[],
    parent: Point,
    center: Point,
): void {
    const points = fanAround(parent, center, sessions.length);
    sessions.forEach((session, index) => positions.set(sessionKey(session.id), points[index]));
}

/** Return one evenly spaced point on an orbit. */
function orbit(index: number, count: number, center: Point, radius: number): Point {
    const angle = (2 * Math.PI * index) / Math.max(count, 1) - Math.PI / 2;
    return { x: center.x + Math.cos(angle) * radius, y: center.y + Math.sin(angle) * radius };
}

/** Build an internal key for graph joins. */
export const agentKey = (id: number) => `agent:${id}`;
/** Build an internal key for graph joins. */
export const sessionKey = (id: number) => `session:${id}`;
