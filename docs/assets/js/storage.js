// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

/**
 * Returns localStorage, or null when the browser blocks access to it, as reading the property throws in that case.
 */
export function browserStorage() {
    try {
        return window.localStorage;
    } catch {
        return null;
    }
}
