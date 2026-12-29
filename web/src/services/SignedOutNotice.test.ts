// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { clearSignedOutNotice, hasSignedOutNotice, setSignedOutNotice } from "@services/SignedOutNotice";

beforeEach(() => {
    globalThis.sessionStorage.clear();
});

afterEach(() => {
    vi.unstubAllGlobals();
});

it("has no notice until one is set", () => {
    expect(hasSignedOutNotice()).toBe(false);

    setSignedOutNotice();

    expect(hasSignedOutNotice()).toBe(true);
});

it("clears the notice", () => {
    setSignedOutNotice();
    clearSignedOutNotice();

    expect(hasSignedOutNotice()).toBe(false);
});

it("has no notice when storage isn't allowed", () => {
    const denied = () => {
        throw new DOMException("denied", "SecurityError");
    };

    vi.stubGlobal("sessionStorage", { getItem: denied, removeItem: denied, setItem: denied });

    expect(() => setSignedOutNotice()).not.toThrow();
    expect(hasSignedOutNotice()).toBe(false);
    expect(() => clearSignedOutNotice()).not.toThrow();
});
