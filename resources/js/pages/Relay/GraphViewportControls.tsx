// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** Full screen state and toggle the controls render. */
type FullscreenControl = { active: boolean; toggle: () => void };

/** Zoom and full screen actions with the current zoom level. */
type ControlsProps = {
    scale: number;
    onZoomIn: () => void;
    onZoomOut: () => void;
    onReset: () => void;
    fullscreen?: FullscreenControl;
};

const panelClass =
    'absolute right-3 bottom-3 z-10 flex items-center gap-1 rounded-lg border border-white/10 bg-black/60 p-1 text-sm';
const buttonClass =
    'min-w-8 rounded-md px-2 py-1 hover:bg-white/10 focus-visible:outline focus-visible:outline-white/40';

/** Zoom in, zoom out, reset and full screen buttons, with the current zoom level. */
export function GraphViewportControls({ scale, onZoomIn, onZoomOut, onReset, fullscreen }: ControlsProps) {
    return (
        <div className={panelClass} onPointerDown={(event) => event.stopPropagation()}>
            <ControlButton label="Zoom out" onClick={onZoomOut} text="−" />
            <span className="w-12 text-center text-xs tabular-nums opacity-70">{Math.round(scale * 100)}%</span>
            <ControlButton label="Zoom in" onClick={onZoomIn} text="+" />
            <ControlButton label="Reset zoom and position" onClick={onReset} text="Reset" />
            {fullscreen && <FullscreenButton fullscreen={fullscreen} />}
        </div>
    );
}

/** Enters or leaves full screen. */
function FullscreenButton({ fullscreen }: { fullscreen: FullscreenControl }) {
    const label = fullscreen.active ? 'Exit full screen' : 'Full screen';
    return <ControlButton label={label} onClick={fullscreen.toggle} text={fullscreen.active ? 'Exit' : '⛶'} />;
}

/** One small control button. */
function ControlButton({ label, onClick, text }: { label: string; onClick: () => void; text: string }) {
    return (
        <button type="button" aria-label={label} title={label} onClick={onClick} className={buttonClass}>
            {text}
        </button>
    );
}
