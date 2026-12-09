// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { GraphChart } from 'echarts/charts';
import { TooltipComponent } from 'echarts/components';
import * as echarts from 'echarts/core';
import { SVGRenderer } from 'echarts/renderers';
import type { EChartsCoreOption } from 'echarts/core';
import ReactECharts from 'echarts-for-react/lib/core';
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { projectionTransform } from './chartProjection';
import { GraphViewportControls } from './GraphViewportControls';
import { TopologyOverlay } from './TopologyOverlay';
import type { Agent, Conversation, RelayMessage } from './types';
import { useChartProjection } from './useChartProjection';
import { useFullscreen } from './useFullscreen';
import { useGraphViewport } from './useGraphViewport';

// A column in the top right corner, clear of the cards and the zoom buttons; panning passes through it.
const fullscreenLegendClass =
    'pointer-events-none absolute top-3 right-3 z-10 rounded-lg border border-white/10 bg-[#101312]/90 px-3 py-2 backdrop-blur [&>div]:flex-col [&>div]:items-start [&>div]:gap-1.5';

// SVG keeps the graph sharp when the view is zoomed with a CSS transform.
echarts.use([GraphChart, TooltipComponent, SVGRenderer]);

/** Cartesian coordinate used by graph nodes and animated routes. */
type Point = { x: number; y: number };
/** Pixel dimensions of the topology chart container. */
type Dimensions = { width: number; height: number };
/** ECharts node shape with the style fields used by this graph. */
type Node = {
    id: string;
    name: string;
    x: number;
    y: number;
    symbolSize: number;
    itemStyle: Record<string, string | number>;
    label: Record<string, string | number | boolean>;
};
/** SVG path and delivery-state color for one recipient route. */
type Flow = { id: string; path: string; color: string };

/** Render the relay hub, connected agents, conversations, and recent delivery direction. */
export function AgentTopology({
    agents,
    conversations,
    messages,
    overlay,
    legend,
}: {
    agents: Agent[];
    conversations: Conversation[];
    messages: RelayMessage[];
    /** Cards shown over the graph in full screen. */
    overlay?: ReactNode;
    /** Legend shown in the top right corner of the graph in full screen. */
    legend?: ReactNode;
}) {
    const container = useRef<HTMLDivElement>(null);
    const [size, setSize] = useState({ width: 800, height: 430 });
    const [reducedMotion, setReducedMotion] = useState(false);
    useEffect(() => observeTopologySize(container, setSize), []);
    useEffect(() => observeMotionPreference(setReducedMotion), []);
    const viewport = useGraphViewport(container);
    const fullscreen = useFullscreen(container);
    const { projection, chartEvents } = useChartProjection();
    const option = useMemo(() => createTopologyOption(agents, conversations, size), [agents, conversations, size]);
    const flows = useMemo(() => createAnimatedFlows(agents, messages, size), [agents, messages, size]);
    return (
        <div
            ref={container}
            className={`${fullscreen.windowed ? 'fixed inset-0 z-50 h-screen bg-[#101312]' : 'relative h-[430px]'} w-full cursor-grab touch-none overflow-hidden active:cursor-grabbing [&:fullscreen]:h-screen [&:fullscreen]:bg-[#101312]`}
            {...viewport.panHandlers}
        >
            <div className="absolute inset-0 origin-top-left" style={{ transform: viewport.transform }}>
                {!reducedMotion && (
                    <div
                        className="pointer-events-none absolute inset-0 origin-top-left"
                        style={{ transform: projectionTransform(projection) }}
                    >
                        <FlowOverlay flows={flows} size={size} />
                    </div>
                )}
                <ReactECharts
                    echarts={echarts}
                    option={option}
                    style={{ height: '100%', position: 'relative', width: '100%', zIndex: 1 }}
                    opts={{ renderer: 'svg' }}
                    onEvents={chartEvents}
                />
            </div>
            <GraphViewportControls
                scale={viewport.scale}
                onZoomIn={viewport.zoomIn}
                onZoomOut={viewport.zoomOut}
                onReset={viewport.reset}
                fullscreen={fullscreen}
            />
            {fullscreen.active && overlay && <TopologyOverlay>{overlay}</TopologyOverlay>}
            {fullscreen.active && legend && <div className={fullscreenLegendClass}>{legend}</div>}
        </div>
    );
}

/** Observe container dimensions so the graph remains centered when its panel resizes. */
function observeTopologySize(
    container: React.RefObject<HTMLDivElement | null>,
    setSize: (size: { width: number; height: number }) => void,
): () => void {
    if (!container.current) return () => undefined;
    const observer = new ResizeObserver(([entry]) =>
        setSize({ width: entry.contentRect.width, height: entry.contentRect.height }),
    );
    observer.observe(container.current);
    return () => observer.disconnect();
}

/** Respect the viewer's operating-system preference for reduced motion. */
function observeMotionPreference(setReducedMotion: (reduced: boolean) => void): () => void {
    const preference = window.matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => setReducedMotion(preference.matches);
    update();
    preference.addEventListener('change', update);
    return () => preference.removeEventListener('change', update);
}

/** Build a hub-and-spoke ECharts option using only local display labels. */
function createTopologyOption(agents: Agent[], conversations: Conversation[], size: Dimensions): EChartsCoreOption {
    const { center, radius } = topologyDimensions(size);
    const nodes = [
        relayNode(center),
        ...conversationNodes(conversations, center, radius * 0.55),
        ...agentNodes(agents, center, radius),
    ];
    const edges = conversations.flatMap((conversation) => conversationEdges(conversation, agents));
    return {
        animationDuration: 300,
        tooltip: { show: false },
        series: [
            {
                type: 'graph',
                layout: 'none',
                roam: false,
                data: nodes,
                edges,
                lineStyle: { color: '#64748b', width: 1.5, curveness: 0.08 },
                label: { position: 'bottom', distance: 8 },
                emphasis: { focus: 'adjacency', lineStyle: { width: 3 } },
            },
        ],
    };
}

/** Calculate graph center and agent orbit from the current panel size. */
function topologyDimensions(size: Dimensions): { center: Point; radius: number } {
    const radius = Math.min(size.width, size.height) * 0.36;
    return { center: { x: size.width / 2, y: size.height / 2 }, radius };
}

/** Create the fixed relay hub node. */
function relayNode(center: Point): Node {
    return {
        id: 'relay',
        name: 'Agent Relay',
        ...center,
        symbolSize: 72,
        itemStyle: { color: '#10b981', borderColor: '#a7f3d0', borderWidth: 2 },
        label: { show: true, color: '#ecfdf5', fontWeight: 'bold' },
    };
}

/** Position conversations on an inner ring without exposing numeric keys. */
function conversationNodes(conversations: Conversation[], center: Point, radius: number): Node[] {
    return conversations.map((conversation, index) => ({
        id: `conversation:${conversation.id}`,
        name: conversation.name || conversation.members.join(' ↔ ') || 'Agent conversation',
        ...orbitPoint(index, conversations.length, center, radius),
        symbolSize: 34,
        itemStyle: { color: '#6366f1', borderColor: '#c7d2fe', borderWidth: 1 },
        label: { show: true, color: '#c7d2fe', fontSize: 11 },
    }));
}

/** Position agents on the outer ring and highlight pending inboxes. */
function agentNodes(agents: Agent[], center: Point, radius: number): Node[] {
    return agents.map((agent, index) => ({
        id: `agent:${agent.id}`,
        name: agent.pendingInboxCount ? `${agent.name} · ${agent.pendingInboxCount} pending` : agent.name,
        ...orbitPoint(index, agents.length, center, radius),
        symbolSize: 22,
        itemStyle: { color: agent.pendingInboxCount ? '#f59e0b' : '#38bdf8' },
        label: { show: true, color: '#dbeafe', fontSize: 11 },
    }));
}

/** Find the corresponding agent-to-conversation topology links. */
function conversationEdges(
    conversation: Conversation,
    agents: Agent[],
): { source: string; target: string; lineStyle: Record<string, number | string> }[] {
    return [
        {
            source: 'relay',
            target: `conversation:${conversation.id}`,
            lineStyle: { color: '#818cf8', opacity: 0.65, width: 2 },
        },
        ...agents
            .filter((agent) => conversation.members.includes(agent.name))
            .map((agent) => ({
                source: `conversation:${conversation.id}`,
                target: `agent:${agent.id}`,
                lineStyle: { color: '#38bdf8', opacity: 0.5 },
            })),
    ];
}

/** Return one evenly spaced point on a circular orbit. */
function orbitPoint(index: number, count: number, center: Point, radius: number): Point {
    const angle = (2 * Math.PI * index) / Math.max(count, 1) - Math.PI / 2;
    return { x: center.x + Math.cos(angle) * radius, y: center.y + Math.sin(angle) * radius };
}

/** Build animated routes from sender through the relay to each recipient. */
function createAnimatedFlows(agents: Agent[], messages: RelayMessage[], size: Dimensions): Flow[] {
    const { center, radius } = topologyDimensions(size);
    const positions = new Map(
        agents.map((agent, index) => [agent.id, orbitPoint(index, agents.length, center, radius)]),
    );
    return messages.slice(0, 8).flatMap((message) => messageFlows(message, positions, center));
}

/** Create all recipient paths for one encrypted message route. */
function messageFlows(message: RelayMessage, positions: Map<number, Point>, center: Point): Flow[] {
    const sender = positions.get(message.senderId);
    if (!sender) return [];
    return message.recipients.flatMap((recipient) =>
        recipientFlow(message, recipient.id, recipient.acknowledged, sender, positions.get(recipient.id), center),
    );
}

/** Create one visible path when sender and recipient are distinct known agents. */
function recipientFlow(
    message: RelayMessage,
    recipientId: number,
    acknowledged: boolean,
    sender: Point,
    target: Point | undefined,
    center: Point,
): Flow[] {
    if (!target || recipientId === message.senderId) return [];
    return [
        {
            id: `${message.id}:${recipientId}`,
            path: `M ${sender.x} ${sender.y} L ${center.x} ${center.y} L ${target.x} ${target.y}`,
            color: acknowledged ? '#34d399' : '#fbbf24',
        },
    ];
}

/** Display animated delivery paths while honoring reduced motion settings. */
function FlowOverlay({ flows, size }: { flows: Flow[]; size: Dimensions }) {
    return (
        <svg
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 z-0 h-full w-full"
            viewBox={`0 0 ${size.width} ${size.height}`}
            preserveAspectRatio="none"
        >
            {flows.map((flow) => (
                <g key={flow.id}>
                    <path d={flow.path} fill="none" stroke={flow.color} strokeDasharray="4 7" strokeOpacity="0.24" />
                    <polygon points="-7,-4 7,0 -7,4" fill={flow.color}>
                        <animateMotion dur="4s" path={flow.path} repeatCount="indefinite" rotate="auto" />
                    </polygon>
                </g>
            ))}
        </svg>
    );
}
