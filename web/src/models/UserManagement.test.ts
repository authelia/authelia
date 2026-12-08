// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    attributeFormPath,
    attributeLabel,
    changedFormFields,
    compileNameRule,
    extraAttributeName,
    fromExtraFormValues,
    isRequiredAttribute,
    sortRequiredFields,
    toExtraFormValues,
} from "@models/UserManagement";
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

describe("attributeFormPath", () => {
    const testCases = [
        { expected: "display_name", name: "keeps a standard attribute", value: "display_name" },
        { expected: "address.locality", name: "nests an address field", value: "locality" },
        { expected: "extra.custom_field", name: "keeps an ordinary extra attribute", value: "extra.custom_field" },
        {
            expected: "extra.cost%2Ecenter",
            name: "keeps a dotted extra attribute as one key",
            value: "extra.cost.center",
        },
        { expected: "extra.a%5B0%5D%25", name: "encodes brackets and percent signs", value: "extra.a[0]%" },
        { expected: "extra.a%22b%27c%7Cd", name: "encodes quotes and pipes", value: "extra.a\"b'c|d" },
        { expected: "extra.%70rototype", name: "encodes a reserved prototype key", value: "extra.prototype" },
        { expected: "extra.%63onstructor", name: "encodes a reserved constructor key", value: "extra.constructor" },
        { expected: "extra.%5F_proto__", name: "encodes a reserved proto key", value: "extra.__proto__" },
        { expected: "extra.prototypes", name: "keeps a name containing a reserved key", value: "extra.prototypes" },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(attributeFormPath(tc.value)).toBe(tc.expected);
        });
    }
});

describe("extra form values", () => {
    it("round trips the attribute names", () => {
        const extra = { "a[0]%": 2, "cost.center": "x", "cost|center": "y", custom_field: true, prototype: "z" };
        const form = toExtraFormValues(extra);

        expect(form).toEqual({
            "%70rototype": "z",
            "a%5B0%5D%25": 2,
            "cost%2Ecenter": "x",
            "cost%7Ccenter": "y",
            custom_field: true,
        });
        expect(fromExtraFormValues(form)).toEqual(extra);
        expect(extraAttributeName("cost%2Ecenter")).toBe("cost.center");
    });

    it("keeps missing values", () => {
        expect(toExtraFormValues(undefined)).toBeUndefined();
        expect(fromExtraFormValues(undefined)).toBeUndefined();
    });
});

describe("isRequiredAttribute", () => {
    const testCases = [
        { expected: true, name: "matches a standard attribute", required: ["given_name"], value: "given_name" },
        { expected: true, name: "matches a prefixed extra attribute", required: ["extra.id"], value: "extra.id" },
        { expected: true, name: "matches a bare extra attribute", required: ["id"], value: "extra.id" },
        { expected: false, name: "does not match another attribute", required: ["id"], value: "extra.other" },
        {
            expected: false,
            name: "does not match a bare standard attribute",
            required: ["mail"],
            value: "extra.mail",
        },
        { expected: true, name: "matches a prefixed standard name", required: ["extra.mail"], value: "extra.mail" },
        {
            expected: false,
            name: "does not strip a prefix from the required name",
            required: ["extra.id"],
            value: "id",
        },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(isRequiredAttribute(tc.required, tc.value)).toBe(tc.expected);
        });
    }
});

describe("sortRequiredFields", () => {
    it("orders the standard fields first and the extra attributes by name", () => {
        expect(
            sortRequiredFields(["extra.b", "family_name", "extra.a", "given_name"], ["given_name", "family_name"]),
        ).toEqual(["given_name", "family_name", "extra.a", "extra.b"]);
    });
});

describe("changedFormFields", () => {
    it.each([
        ["an unset text attribute left empty", "nickname", { nickname: "" }, {}],
        ["an unset list attribute left empty", "groups", { groups: [] }, {}],
        ["an unset flag left unchecked", "extra.flag", { extra: { flag: false } }, { extra: {} }],
        ["a value set back to what was loaded", "nickname", { nickname: "jo" }, { nickname: "jo" }],
        ["an equal list", "groups", { groups: ["admins"] }, { groups: ["admins"] }],
    ])("ignores %s", (_, name, values, defaults) => {
        expect(changedFormFields([name], values, defaults)).toEqual([]);
    });

    it.each([
        ["a value typed into an unset attribute", { nickname: "jo" }, {}, ["nickname"]],
        ["a cleared attribute", { nickname: "" }, { nickname: "jo" }, ["nickname"]],
        ["a changed list", { groups: ["admins", "dev"] }, { groups: ["admins"] }, ["groups"]],
        ["a nested value", { address: { locality: "Sydney" } }, { address: {} }, ["address.locality"]],
    ])("reports %s", (_, values, defaults, expected) => {
        expect(changedFormFields(expected, values, defaults)).toEqual(expected);
    });
});
