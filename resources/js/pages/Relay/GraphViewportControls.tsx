// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** Zoom in, zoom out and reset buttons, with the current zoom level. */
export function GraphViewportControls({
    scale,
    onZoomIn,
    onZoomOut,
    onReset,
}: {
    scale: number;
    onZoomIn: () => void;
    onZoomOut: () => void;
    onReset: () => void;
}) {
    return (
        <div
            className="absolute right-3 bottom-3 z-10 flex items-center gap-1 rounded-lg border border-white/10 bg-black/60 p-1 text-sm"
            onPointerDown={(event) => event.stopPropagation()}
        >
            <ControlButton label="Zoom out" onClick={onZoomOut}>
                −
            </ControlButton>
            <span className="w-12 text-center text-xs tabular-nums opacity-70">{Math.round(scale * 100)}%</span>
            <ControlButton label="Zoom in" onClick={onZoomIn}>
                +
            </ControlButton>
            <ControlButton label="Reset zoom and position" onClick={onReset}>
                Reset
            </ControlButton>
        </div>
    );
}

/** One small control button. */
function ControlButton({
    label,
    onClick,
    children,
}: {
    label: string;
    onClick: () => void;
    children: React.ReactNode;
}) {
    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            onClick={onClick}
            className="min-w-8 rounded-md px-2 py-1 hover:bg-white/10 focus-visible:outline focus-visible:outline-white/40"
        >
            {children}
        </button>
    );
}
