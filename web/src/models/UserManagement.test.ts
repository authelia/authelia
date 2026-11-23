// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    ValidateEmail,
    attributeLabel,
    compileNameRule,
    getAttributeMetadata,
    isAttributeRequired,
    validateAttributeValue,
} from "@models/UserManagement";
import { NameRuleBody, UserAttributeMetadataBody } from "@services/UserManagement";

const metadata: UserAttributeMetadataBody = {
    required_attributes: ["username", "mail"],
    supported_attributes: {
        birthdate: { type: "date" },
        display_name: { type: "text" },
        groups: { multiple: true, type: "groups" },
        mail: { multiple: true, type: "email" },
        username: { type: "text" },
    },
};

it("validates emails", () => {
    expect(ValidateEmail("john@example.com")).toBe(true);
    expect(ValidateEmail("john+tag@sub.example.co")).toBe(true);
    expect(ValidateEmail("")).toBe(false);
    expect(ValidateEmail("john")).toBe(false);
    expect(ValidateEmail("john@")).toBe(false);
    expect(ValidateEmail("john@example")).toBe(false);
});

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

it("reports required attributes from metadata", () => {
    expect(isAttributeRequired("username", metadata)).toBe(true);
    expect(isAttributeRequired("display_name", metadata)).toBe(false);
    expect(isAttributeRequired("unknown", metadata)).toBe(false);
});

it("looks up attribute metadata", () => {
    expect(getAttributeMetadata("mail", metadata)).toEqual({ multiple: true, type: "email" });
    expect(getAttributeMetadata("unknown", metadata)).toBeUndefined();
});

it("accepts empty values for any attribute type", () => {
    expect(validateAttributeValue("", { type: "email" })).toBeNull();
    expect(validateAttributeValue(undefined, { type: "url" })).toBeNull();
    expect(validateAttributeValue(null, { type: "date" })).toBeNull();
});

it("validates single and multiple email attributes", () => {
    expect(validateAttributeValue("john@example.com", { type: "email" })).toBeNull();
    expect(validateAttributeValue("john", { type: "email" })).toBe("Invalid email format");
    expect(validateAttributeValue(["a@b.co", "c@d.co"], { multiple: true, type: "email" })).toBeNull();
    expect(validateAttributeValue(["a@b.co", "nope"], { multiple: true, type: "email" })).toBe("Invalid email format");
});

it("validates url attributes", () => {
    expect(validateAttributeValue("https://example.com", { type: "url" })).toBeNull();
    expect(validateAttributeValue("not a url", { type: "url" })).toBe("Invalid URL format");
});

it("validates telephone attributes", () => {
    expect(validateAttributeValue("+1 555 1234567", { type: "tel" })).toBeNull();
    expect(validateAttributeValue("(555) 123-4567", { type: "tel" })).toBeNull();
    expect(validateAttributeValue("abc", { type: "tel" })).toBe("Invalid phone number format");
});

it("validates date attributes", () => {
    expect(validateAttributeValue("2020-01-31", { type: "date" })).toBeNull();
    expect(validateAttributeValue("not a date", { type: "date" })).toBe("Invalid date format");
});

it("validates checkbox attributes", () => {
    expect(validateAttributeValue(true, { type: "checkbox" })).toBeNull();
    expect(validateAttributeValue("yes", { type: "checkbox" })).toBe("Invalid boolean value");
});

it("does not validate plain text attributes", () => {
    expect(validateAttributeValue("anything goes", { type: "text" })).toBeNull();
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
