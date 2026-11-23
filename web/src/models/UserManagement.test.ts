// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { attributeLabel, compileNameRule } from "@models/UserManagement";
import { NameRuleBody } from "@services/UserManagement";

const usernameRule: NameRuleBody = {
    email_pattern: "^[a-zA-Z0-9+._~!#$%&'*/=?^{|}-]+@[a-zA-Z0-9-.]+\\.[a-zA-Z0-9-]+$",
    max_length: 100,
    min_length: 1,
    pattern: "^[a-zA-Z0-9._-]{1,100}$",
};

const groupRule: NameRuleBody = {
    max_length: 100,
    min_length: 1,
    pattern: "^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$",
};

describe("compileNameRule", () => {
    const testCases = [
        { name: "accepts a plain username", rule: usernameRule, valid: true, value: "john_doe-1.2" },
        { name: "accepts an email as a username", rule: usernameRule, valid: true, value: "john@example.com" },
        { name: "rejects a username with a comma", rule: usernameRule, valid: false, value: "john,doe" },
        { name: "rejects a username with a space", rule: usernameRule, valid: false, value: "john doe" },
        { name: "rejects an at sign that is not an email", rule: usernameRule, valid: false, value: "not@valid" },
        { name: "rejects an empty username", rule: usernameRule, valid: false, value: "" },
        {
            name: "rejects a username over the maximum length",
            rule: usernameRule,
            valid: false,
            value: "a".repeat(101),
        },
        {
            name: "rejects an email over the maximum length",
            rule: usernameRule,
            valid: false,
            value: `${"a".repeat(95)}@example.com`,
        },
        { name: "accepts a username at the maximum length", rule: usernameRule, valid: true, value: "a".repeat(100) },
        { name: "accepts a group name", rule: groupRule, valid: true, value: "dev-team_1" },
        { name: "accepts a group name with an inner space", rule: groupRule, valid: true, value: "dev team" },
        { name: "accepts a single character group name", rule: groupRule, valid: true, value: "a" },
        { name: "rejects a leading space in a group name", rule: groupRule, valid: false, value: " dev" },
        { name: "rejects a trailing space in a group name", rule: groupRule, valid: false, value: "dev " },
        { name: "rejects only spaces in a group name", rule: groupRule, valid: false, value: " " },
        { name: "rejects a comma in a group name", rule: groupRule, valid: false, value: "dev,ops" },
        { name: "rejects a tab in a group name", rule: groupRule, valid: false, value: "dev\tops" },
        { name: "rejects an at sign in a group name", rule: groupRule, valid: false, value: "a@b.co" },
        { name: "rejects a group name over the maximum length", rule: groupRule, valid: false, value: "a".repeat(101) },
        { name: "accepts a group name at the maximum length", rule: groupRule, valid: true, value: "a".repeat(100) },
        { name: "rejects a multi-line value", rule: groupRule, valid: false, value: "dev\nops" },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            const validator = compileNameRule(tc.rule);

            expect(validator).toBeDefined();
            expect(validator!(tc.value)).toBe(tc.valid);
        });
    }

    it("returns undefined when no rule is served", () => {
        expect(compileNameRule(undefined)).toBeUndefined();
    });

    it("returns undefined when the pattern cannot be compiled", () => {
        expect(compileNameRule({ max_length: 100, min_length: 1, pattern: "(" })).toBeUndefined();
    });

    it("returns undefined when the email pattern cannot be compiled", () => {
        expect(compileNameRule({ ...usernameRule, email_pattern: "[" })).toBeUndefined();
    });

    it("does not accept an email when no email pattern is served", () => {
        expect(compileNameRule(groupRule)!("a@example.com")).toBe(false);
    });
});

describe("attributeLabel", () => {
    const testCases = [
        { expected: "Test Flag", name: "strips the extra prefix and capitalizes words", value: "extra.test_flag" },
        { expected: "Display Name", name: "capitalizes words of a standard attribute", value: "display_name" },
        { expected: "Nick", name: "ignores empty words", value: "__nick_" },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(attributeLabel(tc.value)).toBe(tc.expected);
        });
    }
});
