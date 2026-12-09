// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { useCallback, useEffect, useState } from 'react';

/** How the graph is enlarged: not at all, by the browser's full screen, or over the whole window when the browser refuses full screen. */
type Expansion = 'off' | 'fullscreen' | 'window';

/** Full screen for element, falling back to filling the window; Escape leaves either. */
export function useFullscreen(element: React.RefObject<HTMLElement | null>) {
    const [expansion, setExpansion] = useState<Expansion>('off');
    useEffect(() => followBrowserFullscreen(element, setExpansion), [element]);
    useEffect(() => (expansion === 'window' ? leaveWindowOnEscape(setExpansion) : undefined), [expansion]);
    const toggle = useCallback(() => {
        if (expansion === 'fullscreen') void document.exitFullscreen();
        else if (expansion === 'window') setExpansion('off');
        else enter(element, setExpansion);
    }, [element, expansion]);
    return { active: expansion !== 'off', windowed: expansion === 'window', toggle };
}

/** Asks the browser for full screen, filling the window instead when it refuses. */
function enter(element: React.RefObject<HTMLElement | null>, setExpansion: (expansion: Expansion) => void): void {
    const request = document.fullscreenEnabled ? element.current?.requestFullscreen() : undefined;
    if (!request) setExpansion('window');
    else request.catch(() => setExpansion('window'));
}

/** Tracks the browser's full screen, which the person can also leave with Escape. */
function followBrowserFullscreen(
    element: React.RefObject<HTMLElement | null>,
    setExpansion: React.Dispatch<React.SetStateAction<Expansion>>,
): () => void {
    const update = () =>
        setExpansion((current) =>
            document.fullscreenElement === element.current ? 'fullscreen' : current === 'fullscreen' ? 'off' : current,
        );
    document.addEventListener('fullscreenchange', update);
    return () => document.removeEventListener('fullscreenchange', update);
}

/** Leaves the window-filling view on Escape. */
function leaveWindowOnEscape(setExpansion: (expansion: Expansion) => void): () => void {
    const onKey = (event: KeyboardEvent) => event.key === 'Escape' && setExpansion('off');
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
}
