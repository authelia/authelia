// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import i18next from "i18next";

const units = [
    ["day", 86400],
    ["hour", 3600],
    ["minute", 60],
    ["second", 1],
] as const;

/**
 * Formats a duration in the current language using its two largest units, such as "90 days" or "1 hour, 30 minutes".
 */
export function formatDuration(seconds: number): string {
    let remaining = Math.max(0, Math.floor(seconds));

    const parts: string[] = [];

    for (const [unit, size] of units) {
        const value = Math.floor(remaining / size);

        remaining -= value * size;

        if (value > 0 || (unit === "second" && parts.length === 0)) {
            parts.push(
                new Intl.NumberFormat(i18next.languages, { style: "unit", unit, unitDisplay: "long" }).format(value),
            );
        }
    }

    return new Intl.ListFormat(i18next.languages, { style: "long", type: "unit" }).format(parts.slice(0, 2));
}
