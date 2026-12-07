// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export type PortalSearch = Record<string, string>;

// The backend builds these URLs and reads them back, so values stay plain strings rather than the router's default of
// JSON, which would turn flow_id=123 into a number and write it back quoted. The first value wins for a repeated key,
// matching URLSearchParams.get.
export function parseSearch(search: string): PortalSearch {
    const result: PortalSearch = {};

    for (const [key, value] of new URLSearchParams(search)) {
        if (!(key in result)) {
            result[key] = value;
        }
    }

    return result;
}

export function stringifySearch(search: Record<string, unknown>): string {
    const params = new URLSearchParams();

    for (const [key, value] of Object.entries(search)) {
        if (value !== undefined && value !== null) {
            params.set(key, String(value));
        }
    }

    const result = params.toString();

    return result === "" ? "" : `?${result}`;
}
