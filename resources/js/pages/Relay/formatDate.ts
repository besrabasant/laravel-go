// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** Format a relay timestamp using the viewer's locale. */
export function formatRelayDate(value: string): string {
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value));
}
