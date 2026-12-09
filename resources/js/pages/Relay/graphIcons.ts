// SPDX-License-Identifier: MIT
// Version: 1.0.0

/**
 * SVG path data for the relay graph's icons, each drawn in a 32 × 32 box. Holes (eyes, screens) wind
 * the opposite way to their outline, so the default nonzero fill leaves them empty.
 */
export const graphIcons = {
    /** A speech bubble with its tail at the bottom left. */
    conversation: 'M4,3 H28 A4,4 0 0 1 32,7 V21 A4,4 0 0 1 28,25 H14 L7,31 V25 H4 A4,4 0 0 1 0,21 V7 A4,4 0 0 1 4,3 Z',
    /** A robot head: antenna, ears, two eyes and a mouth. */
    agent:
        'M15,0 H17 V6 H15 Z M4,6 H28 V28 H4 Z M9,12 V18 H14 V12 Z M18,12 V18 H23 V12 Z M10,22 V24 H22 V22 Z ' +
        'M0,13 H4 V21 H0 Z M28,13 H32 V21 H28 Z',
    /** A monitor with its screen and stand. */
    sessionOnline: 'M0,2 H32 V24 H0 Z M3,5 V21 H29 V5 Z M13,24 H19 V28 H24 V31 H8 V28 H13 Z',
    /** The monitor with a slash across its screen. */
    sessionOffline:
        'M0,2 H32 V24 H0 Z M3,5 V21 H29 V5 Z M13,24 H19 V28 H24 V31 H8 V28 H13 Z M7,18 L23,6 L25,8.5 L9,20.5 Z',
} as const;

/** One of the graph's icons. */
export type GraphIcon = keyof typeof graphIcons;

/** Top view of an aeroplane pointing along +x, about 19 px long, centred on the origin. */
export const aeroplanePath =
    'M9,0 L5,-1.2 L1,-1.2 L-3,-7 L-5,-7 L-2.5,-1.2 L-6,-1.2 L-8,-3.5 L-9.5,-3.5 L-8.2,0 ' +
    'L-9.5,3.5 L-8,3.5 L-6,1.2 L-2.5,1.2 L-5,7 L-3,7 L1,1.2 L5,1.2 Z';

/** An icon as an ECharts node symbol. */
export function chartSymbol(icon: GraphIcon): string {
    return `path://${graphIcons[icon]}`;
}
