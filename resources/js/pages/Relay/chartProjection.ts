// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** How the chart maps layout coordinates to pixels: a uniform scale and a shift. */
export type Projection = { scale: number; x: number; y: number };

/** Layout coordinates drawn at the same pixels. */
export const identityProjection: Projection = { scale: 1, x: 0, y: 0 };

/** Distance between the two layout points sampled to measure the scale. */
export const sampleDistance = 100;

/** Projection from where the chart drew layout points (0, 0) and (sampleDistance, 0). */
export function projectionFrom(origin: number[], sample: number[]): Projection {
    return { scale: (sample[0] - origin[0]) / sampleDistance, x: origin[0], y: origin[1] };
}

/** Whether two projections draw the same, so a re-render can be skipped. */
export function sameProjection(a: Projection, b: Projection): boolean {
    return Math.abs(a.scale - b.scale) < 1e-6 && Math.abs(a.x - b.x) < 0.01 && Math.abs(a.y - b.y) < 0.01;
}

/** CSS transform, from the top left corner, that draws layout coordinates where the chart drew them. */
export function projectionTransform(projection: Projection): string {
    return `translate(${projection.x}px, ${projection.y}px) scale(${projection.scale})`;
}
