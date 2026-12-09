// SPDX-License-Identifier: MIT
// Version: 1.0.0

import type { ECharts } from 'echarts/core';
import { useMemo, useState } from 'react';
import { identityProjection, type Projection, projectionFrom, sameProjection, sampleDistance } from './chartProjection';

/** Tracks where the chart draws its layout, after each chart render. The
 * chart fits the layout into its area, so overlays drawn in layout
 * coordinates must follow this projection. Pass chartEvents to the chart. */
export function useChartProjection() {
    const [projection, setProjection] = useState<Projection>(identityProjection);
    const chartEvents = useMemo(() => {
        const finished = (_: unknown, chart: ECharts) => {
            const measured = measureProjection(chart);
            if (measured) setProjection((current) => (sameProjection(current, measured) ? current : measured));
        };
        return { finished };
    }, []);
    return { projection, chartEvents };
}

/** Reads the chart's projection from two layout points, or null before the first draw. */
function measureProjection(chart: ECharts): Projection | null {
    const finder = { seriesIndex: 0 };
    const origin = chart.convertToPixel(finder, [0, 0]) as number[] | undefined;
    const sample = chart.convertToPixel(finder, [sampleDistance, 0]) as number[] | undefined;
    if (!origin || !sample || origin.some(Number.isNaN) || sample.some(Number.isNaN)) return null;
    return projectionFrom(origin, sample);
}
