// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { GraphChart } from 'echarts/charts';
import { TooltipComponent } from 'echarts/components';
import * as echarts from 'echarts/core';
import { SVGRenderer } from 'echarts/renderers';
import ReactECharts from 'echarts-for-react/lib/core';
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { projectionTransform } from './chartProjection';
import { GraphViewportControls } from './GraphViewportControls';
import { TopologyOverlay } from './TopologyOverlay';
import { createAnimatedFlows, createTopologyOption } from './topologyGraph';
import type { Agent, Conversation, RelayMessage, RelaySession } from './types';
import { useChartProjection } from './useChartProjection';
import { useFullscreen } from './useFullscreen';
import { useGraphViewport } from './useGraphViewport';

// A column in the top right corner, clear of the cards and the zoom buttons; panning passes through it.
const fullscreenLegendClass =
    'pointer-events-none absolute top-3 right-3 z-10 rounded-lg border border-white/10 bg-[#101312]/90 px-3 py-2 backdrop-blur [&>div]:flex-col [&>div]:items-start [&>div]:gap-1.5';

// SVG keeps the graph sharp when the view is zoomed with a CSS transform.
echarts.use([GraphChart, TooltipComponent, SVGRenderer]);

/** Render agents, sessions, conversations, and accurately aligned delivery paths. */
export function AgentTopology({
    agents,
    sessions,
    conversations,
    messages,
    overlay,
    legend,
}: {
    agents: Agent[];
    sessions: RelaySession[];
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
    useEffect(() => observeSize(container, setSize), []);
    useEffect(() => observeMotion(setReducedMotion), []);
    const viewport = useGraphViewport(container);
    const fullscreen = useFullscreen(container);
    const { projection, chartEvents } = useChartProjection();
    const option = useMemo(
        () => createTopologyOption(agents, sessions, conversations, size),
        [agents, sessions, conversations, size],
    );
    const flows = useMemo(
        () => createAnimatedFlows(agents, sessions, messages, size),
        [agents, sessions, messages, size],
    );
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

/** Keep the graph centered as its card changes size. */
function observeSize(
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

/** Disable animated paths when the operating system requests reduced motion. */
function observeMotion(setReducedMotion: (reduced: boolean) => void): () => void {
    const preference = window.matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => setReducedMotion(preference.matches);
    update();
    preference.addEventListener('change', update);
    return () => preference.removeEventListener('change', update);
}

/** Draw recent delivery paths without intercepting graph interactions. */
function FlowOverlay({
    flows,
    size,
}: {
    flows: { id: string; path: string; color: string }[];
    size: { width: number; height: number };
}) {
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
