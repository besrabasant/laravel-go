// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** Zoom and pan of the agent graph: a scale and an offset in pixels. */
export type Viewport = { scale: number; x: number; y: number };

/** A point in the graph container, in pixels from its top left corner. */
export type Point = { x: number; y: number };

/** The unzoomed, unpanned view. */
export const initialViewport: Viewport = { scale: 1, x: 0, y: 0 };

/** Zoom factor of one button press; a wheel notch uses its square root. */
export const zoomStep = 1.25;

const minScale = 0.5;
const maxScale = 4;

/** Zooms by factor while keeping point fixed on screen, within 0.5x to 4x. */
export function zoomAt(viewport: Viewport, factor: number, point: Point): Viewport {
    const scale = Math.min(maxScale, Math.max(minScale, viewport.scale * factor));
    const ratio = scale / viewport.scale;
    return { scale, x: point.x - (point.x - viewport.x) * ratio, y: point.y - (point.y - viewport.y) * ratio };
}

/** Moves the view by dx and dy pixels. */
export function panBy(viewport: Viewport, dx: number, dy: number): Viewport {
    return { ...viewport, x: viewport.x + dx, y: viewport.y + dy };
}

/** CSS transform that applies the view to a layer whose origin is its top left. */
export function viewportTransform(viewport: Viewport): string {
    return `translate(${viewport.x}px, ${viewport.y}px) scale(${viewport.scale})`;
}
