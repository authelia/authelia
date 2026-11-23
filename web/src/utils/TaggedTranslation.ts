// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export const tagged = (key: string, opts?: Record<string, unknown>): string =>
    `⟦${key}${opts ? `|${JSON.stringify(opts)}` : ""}⟧`;

export const untagged = (text: string): string => {
    const stripped = text.replaceAll(/⟦[^⟦⟧]*⟧/g, "").replaceAll(/«[^»]*»/g, "");

    return stripped === text ? text.trim() : untagged(stripped);
};
