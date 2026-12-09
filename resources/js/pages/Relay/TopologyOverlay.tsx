// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { type ReactNode, useEffect, useRef, useState } from 'react';

/** Cards floating over the full screen graph, which the person can hide; they scroll, select and click as usual. */
export function TopologyOverlay({ children }: { children: ReactNode }) {
    const panel = useRef<HTMLDivElement>(null);
    const [shown, setShown] = useState(true);
    useEffect(() => keepWheelInside(panel.current), [shown]);
    return (
        <div
            ref={panel}
            className="absolute top-3 bottom-16 left-3 z-10 flex w-[min(26rem,calc(100%-1.5rem))] cursor-auto flex-col gap-3"
            onPointerDown={(event) => event.stopPropagation()}
        >
            <button type="button" onClick={() => setShown(!shown)} className={toggleClass}>
                {shown ? 'Hide cards' : 'Show cards'}
            </button>
            {shown && <div className={cardsClass}>{children}</div>}
        </div>
    );
}

const toggleClass =
    'self-start rounded-md border border-white/10 bg-black/60 px-3 py-1 text-sm hover:bg-white/10 focus-visible:outline focus-visible:outline-white/40';
// The cards keep their page styles; over the graph they need a solid, blurred background.
const cardsClass =
    'min-h-0 space-y-3 overflow-y-auto overscroll-contain pr-1 [scrollbar-color:rgb(255_255_255/0.2)_transparent] [scrollbar-width:thin] [&_section]:mb-0 [&_section]:bg-slate-950/85 [&_section]:backdrop-blur';

/** Lets the wheel scroll the cards instead of zooming the graph behind them. */
function keepWheelInside(element: HTMLElement | null): () => void {
    if (!element) return () => undefined;
    const stop = (event: WheelEvent) => event.stopPropagation();
    element.addEventListener('wheel', stop);
    return () => element.removeEventListener('wheel', stop);
}
