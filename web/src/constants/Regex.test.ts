// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { REGEX } from "@constants/Regex";

describe("REGEX.EMAIL", () => {
    const testCases = [
        { expected: true, name: "accepts an ordinary address", value: "alice@example.com" },
        { expected: true, name: "accepts a dotted local part", value: "alice.smith@example.com" },
        { expected: true, name: "accepts a subdomain", value: "alice@mail.example.com" },
        { expected: false, name: "rejects a leading dot", value: ".alice@example.com" },
        { expected: false, name: "rejects a trailing dot", value: "alice.@example.com" },
        { expected: false, name: "rejects consecutive dots", value: "alice..smith@example.com" },
        { expected: false, name: "rejects an empty domain label", value: "alice@example..com" },
        { expected: false, name: "rejects a missing domain", value: "alice@" },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(REGEX.EMAIL.test(tc.value)).toBe(tc.expected);
        });
    }
});
