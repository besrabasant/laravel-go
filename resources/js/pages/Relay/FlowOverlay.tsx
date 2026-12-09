// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { useCallback } from 'react';
import { aeroplanePath } from './graphIcons';
import type { Flow } from './trafficFlows';

/** How long a live message takes to travel from its sender to its recipient. */
const travelSeconds = 2.4;

/** Draw delivery paths without intercepting graph interactions; live messages travel once. */
export function FlowOverlay({ flows, size }: { flows: Flow[]; size: { width: number; height: number } }) {
    return (
        <svg
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 z-0 h-full w-full"
            viewBox={`0 0 ${size.width} ${size.height}`}
            preserveAspectRatio="none"
        >
            {flows.map((flow) => (
                <g key={flow.id} className="transition-opacity duration-[3500ms]" opacity={flow.read ? 0 : 1}>
                    <path
                        d={flow.path}
                        fill="none"
                        stroke={flow.color}
                        strokeDasharray="4 7"
                        strokeOpacity={flow.moving ? 0.5 : 0.2}
                    />
                    {flow.moving && <TravellingPlane path={flow.path} color={flow.color} />}
                </g>
            ))}
        </svg>
    );
}

/**
 * An aeroplane that carries the message along the path once and stays at the recipient. The
 * animation starts when the plane is added: SVG would otherwise time it from when the page loaded,
 * so it would already be over.
 */
function TravellingPlane({ path, color }: { path: string; color: string }) {
    // Stable, so a re-render does not start the journey again.
    const start = useCallback((motion: SVGAnimateMotionElement | null) => motion?.beginElement(), []);
    return (
        <g>
            <path d={aeroplanePath} fill={color} stroke="white" strokeWidth={0.6} strokeLinejoin="round" />
            <animateMotion
                ref={start}
                begin="indefinite"
                dur={`${travelSeconds}s`}
                fill="freeze"
                path={path}
                rotate="auto"
            />
        </g>
    );
}
