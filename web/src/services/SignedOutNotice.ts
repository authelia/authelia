// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

const key = "authelia.signed-out";

export function setSignedOutNotice() {
    try {
        globalThis.sessionStorage.setItem(key, "true");
    } catch {
        // The notice isn't shown when the browser doesn't allow storage.
    }
}

export function hasSignedOutNotice() {
    try {
        return globalThis.sessionStorage.getItem(key) !== null;
    } catch {
        return false;
    }
}

export function clearSignedOutNotice() {
    try {
        globalThis.sessionStorage.removeItem(key);
    } catch {
        // There's nothing to clear when the browser doesn't allow storage.
    }
}
