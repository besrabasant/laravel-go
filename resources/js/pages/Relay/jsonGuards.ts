// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** Narrow a parsed JSON value to an object. */
export function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null;
}

/** Accept only a non-negative integer: a total or an identifier (zero for none). */
export function isCount(value: unknown): value is number {
    return Number.isInteger(value) && (value as number) >= 0;
}
