// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** A position on the graph, in layout coordinates. */
export type Point = { x: number; y: number };
/** Side of a node its label is drawn on. */
export type LabelSide = 'top' | 'bottom';
/** A label drawn along a session's spoke, reading away from its agent. */
export type SpokeLabel = { position: 'left' | 'right'; rotate: number };

/** Widest fan of sessions: 45 degrees either side, clear of the agent's label and the graph's top and bottom edges. */
const fanSpan = Math.PI / 2;
/** Smallest spoke length, and the arc between neighbouring sessions, so rotated labels do not touch. */
const minimumSpoke = 48;
const sessionSpacing = 18;

/** Session points fanned sideways from parent, on the side away from the relay at center. */
export function fanAround(parent: Point, center: Point, count: number): Point[] {
    const outward = sidewaysAway(parent, center);
    const span = count > 1 ? Math.min(fanSpan, (count - 1) * 0.6) : 0;
    const spoke = Math.max(minimumSpoke, span ? (sessionSpacing * (count - 1)) / span : 0);
    return Array.from({ length: count }, (_, index) => {
        const angle = outward + (count > 1 ? (index / (count - 1) - 0.5) * span : 0);
        return { x: parent.x + Math.cos(angle) * spoke, y: parent.y + Math.sin(angle) * spoke };
    });
}

/** A label along the spoke from parent to point, turned so it never reads upside down. */
export function spokeLabel(parent: Point, point: Point): SpokeLabel {
    const degrees = (Math.atan2(point.y - parent.y, point.x - parent.x) * 180) / Math.PI;
    if (Math.abs(degrees) <= 90) return { position: 'right', rotate: -degrees };
    return { position: 'left', rotate: 180 - degrees };
}

/** Above or below node, whichever faces center: away from its sessions, and never toward a neighbour level with it. */
export function sideToward(node: Point, center: Point): LabelSide {
    return center.y > node.y ? 'bottom' : 'top';
}

/** Left or right, whichever points away from center; up or down for a node nearly above or below it. */
function sidewaysAway(node: Point, center: Point): number {
    const dx = node.x - center.x;
    const dy = node.y - center.y;
    if (Math.abs(dx) >= Math.abs(dy) / 4) return dx >= 0 ? 0 : Math.PI;
    return dy < 0 ? -Math.PI / 2 : Math.PI / 2;
}
