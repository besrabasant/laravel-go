// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { useEffect, useState } from 'react';
import { initialRelayCountsState, parseRelayCounts, type RelayCountsState } from './liveCounts';

/** Same-origin, loopback-only server-sent events stream of the relay's pending counts. */
export const relayCountsStreamUrl = '/relay/counts/stream';

type SetCounts = (update: (state: RelayCountsState) => RelayCountsState) => void;

/**
 * Keep the relay's live pending counts from its event stream. The browser's EventSource reconnects
 * on its own (the server asks for three seconds) and the server sends a fresh snapshot on every
 * connection, so `connected` only reports whether the numbers are live right now. The stream is
 * closed when the component unmounts.
 */
export function useRelayCounts(url: string = relayCountsStreamUrl): RelayCountsState {
    const [state, setState] = useState<RelayCountsState>(initialRelayCountsState);
    useEffect(() => {
        const source = new EventSource(url);
        listenForCounts(source, setState);
        return () => source.close();
    }, [url]);
    return state;
}

/** Wire the stream's events to state: open and error toggle `connected`, `counts` replaces the totals. */
function listenForCounts(source: EventSource, setState: SetCounts) {
    source.addEventListener('open', () => setState((state) => ({ ...state, connected: true })));
    source.addEventListener('error', () => setState((state) => ({ ...state, connected: false })));
    source.addEventListener('counts', (event: MessageEvent<string>) => {
        const counts = parseRelayCounts(event.data);
        if (counts) {
            setState(() => ({ ...counts, connected: true }));
        }
    });
}
