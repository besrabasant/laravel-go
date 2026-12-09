// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { useCallback, useEffect, useRef, useState } from 'react';
import {
    initialViewport,
    panBy,
    type Point,
    type Viewport,
    viewportTransform,
    zoomAt,
    zoomStep,
} from './graphViewport';

/** Pointer handlers that pan the view while a pointer is held down. */
export type PanHandlers = {
    onPointerDown: (event: React.PointerEvent<HTMLElement>) => void;
    onPointerMove: (event: React.PointerEvent<HTMLElement>) => void;
    onPointerUp: (event: React.PointerEvent<HTMLElement>) => void;
    onPointerCancel: (event: React.PointerEvent<HTMLElement>) => void;
};

/** Zoom and pan state of the graph in container, with its controls. */
export function useGraphViewport(container: React.RefObject<HTMLDivElement | null>) {
    const [viewport, setViewport] = useState<Viewport>(initialViewport);
    useEffect(() => listenForWheelZoom(container, setViewport), [container]);
    const zoomCenter = useCallback(
        (factor: number) => setViewport((current) => zoomAt(current, factor, centerOf(container))),
        [container],
    );
    return {
        transform: viewportTransform(viewport),
        scale: viewport.scale,
        zoomIn: () => zoomCenter(zoomStep),
        zoomOut: () => zoomCenter(1 / zoomStep),
        reset: () => setViewport(initialViewport),
        panHandlers: usePanHandlers(setViewport),
    };
}

/** Zooms around the cursor on each wheel notch, instead of scrolling the page. */
function listenForWheelZoom(
    container: React.RefObject<HTMLDivElement | null>,
    setViewport: React.Dispatch<React.SetStateAction<Viewport>>,
): () => void {
    const element = container.current;
    if (!element) return () => undefined;
    const onWheel = (event: WheelEvent) => {
        event.preventDefault();
        const factor = event.deltaY < 0 ? Math.sqrt(zoomStep) : 1 / Math.sqrt(zoomStep);
        setViewport((current) => zoomAt(current, factor, pointIn(element, event)));
    };
    element.addEventListener('wheel', onWheel, { passive: false });
    return () => element.removeEventListener('wheel', onWheel);
}

/** Pans by the pointer's movement while it is held down on the graph. */
function usePanHandlers(setViewport: React.Dispatch<React.SetStateAction<Viewport>>): PanHandlers {
    const last = useRef<Point | null>(null);
    const release = (event: React.PointerEvent<HTMLElement>) => {
        last.current = null;
        event.currentTarget.releasePointerCapture(event.pointerId);
    };
    return {
        onPointerDown: (event) => {
            last.current = { x: event.clientX, y: event.clientY };
            event.currentTarget.setPointerCapture(event.pointerId);
        },
        onPointerMove: (event) => panWithPointer(last, event, setViewport),
        onPointerUp: release,
        onPointerCancel: release,
    };
}

/** Moves the view by the pointer's travel since last, if it is held down. */
function panWithPointer(
    last: React.RefObject<Point | null>,
    event: React.PointerEvent<HTMLElement>,
    setViewport: React.Dispatch<React.SetStateAction<Viewport>>,
): void {
    const from = last.current;
    if (!from) return;
    last.current = { x: event.clientX, y: event.clientY };
    setViewport((current) => panBy(current, event.clientX - from.x, event.clientY - from.y));
}

/** The point of a mouse event inside element. */
function pointIn(element: HTMLElement, event: MouseEvent): Point {
    const box = element.getBoundingClientRect();
    return { x: event.clientX - box.left, y: event.clientY - box.top };
}

/** The center of the container, where the zoom buttons zoom around. */
function centerOf(container: React.RefObject<HTMLDivElement | null>): Point {
    const box = container.current?.getBoundingClientRect();
    return { x: (box?.width ?? 0) / 2, y: (box?.height ?? 0) / 2 };
}
