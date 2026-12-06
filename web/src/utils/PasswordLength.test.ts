// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";

describe("PasswordLength", () => {
    const testCases = [
        { expected: false, name: "ShouldAllowEmpty", value: "" },
        { expected: false, name: "ShouldAllowExactlyMaxBytes", value: "a".repeat(PasswordMaxLength) },
        { expected: true, name: "ShouldRejectOneByteOverMax", value: "a".repeat(PasswordMaxLength + 1) },
        { expected: false, name: "ShouldAllowMultiByteExactlyMaxBytes", value: "é".repeat(PasswordMaxLength / 2) },
        {
            expected: true,
            name: "ShouldRejectMultiByteOverMaxBytesWhileUnderMaxCharacters",
            value: "é".repeat(PasswordMaxLength / 2 + 1),
        },
        { expected: true, name: "ShouldCountSurrogatePairsAsFourBytes", value: "😀".repeat(PasswordMaxLength / 4 + 1) },
    ];

    it("ShouldExposeTheMaximumLength", () => {
        expect(PasswordMaxLength).toBe(256);
    });

    testCases.forEach((tc) => {
        it(tc.name, () => {
            expect(isPasswordTooLong(tc.value)).toBe(tc.expected);
        });
    });
});
