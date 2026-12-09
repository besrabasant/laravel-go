// SPDX-License-Identifier: MIT
// Version: 1.0.0

import { useEffect, useRef, useState } from 'react';
import { parseAcknowledgedTraffic, parseRoutedTraffic } from './liveTraffic';
import { addRouted, type Flight, markRead, pruneFlights, type SessionOwner } from './trafficFlights';
import type { RelaySession } from './types';

/** Same-origin, loopback-only server-sent events stream of the relay's message traffic. */
export const relayTrafficStreamUrl = '/relay/traffic/stream';

/** Live flights on the graph and whether the stream is open. */
export type LiveTraffic = { flights: Flight[]; connected: boolean };

type SetFlights = (update: (flights: Flight[]) => Flight[]) => void;

/**
 * Follow the relay's traffic as it happens: each send adds a flight per recipient, each
 * acknowledgement marks one read, and finished flights are dropped every second. The server
 * replays nothing, so after a reconnect only later traffic appears. Sessions resolve a send's
 * target session to the recipient that owns it.
 */
export function useLiveTraffic(sessions: RelaySession[], url: string = relayTrafficStreamUrl): LiveTraffic {
    const [flights, setFlights] = useState<Flight[]>([]);
    const [connected, setConnected] = useState(false);
    const owners = useRef<SessionOwner>(() => undefined);
    owners.current = (id) => sessions.find((session) => session.id === id)?.agentId;
    useEffect(() => {
        const source = new EventSource(url);
        source.addEventListener('open', () => setConnected(true));
        source.addEventListener('error', () => setConnected(false));
        listenForTraffic(source, setFlights, (id) => owners.current(id));
        const timer = window.setInterval(() => setFlights((current) => pruneFlights(current, Date.now())), 1000);
        return () => {
            source.close();
            window.clearInterval(timer);
        };
    }, [url]);
    return { flights, connected };
}

/** Turn `routed` and `acknowledged` events into flight updates, ignoring malformed ones. */
function listenForTraffic(source: EventSource, setFlights: SetFlights, ownerOf: SessionOwner) {
    source.addEventListener('routed', (event: MessageEvent<string>) => {
        const routed = parseRoutedTraffic(event.data);
        if (routed) setFlights((current) => addRouted(current, routed, ownerOf, Date.now()));
    });
    source.addEventListener('acknowledged', (event: MessageEvent<string>) => {
        const acknowledged = parseAcknowledgedTraffic(event.data);
        if (acknowledged) setFlights((current) => markRead(current, acknowledged, Date.now()));
    });
}
