// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { AxiosError, AxiosResponse } from "axios";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { ErrorCodeTranslationKeys, getErrorCode, isErrorCode, translateErrorCode } from "@services/ErrorCode";
import { ServiceError } from "@services/ServiceError";

const translate = vi.fn((key: string) => `t:${key}`);

beforeEach(() => {
    translate.mockClear();
});

it("translates a known code in the portal namespace", () => {
    expect(translateErrorCode(translate, "password_policy", "fallback")).toBe(
        "t:Your supplied password does not meet the password policy requirements",
    );
    expect(translate).toHaveBeenCalledWith("Your supplied password does not meet the password policy requirements", {
        ns: "portal",
    });
});

it("returns the fallback for an unknown code", () => {
    expect(translateErrorCode(translate, "not_a_code", "fallback")).toBe("fallback");
    expect(translate).not.toHaveBeenCalled();
});

it("returns the fallback for a missing code", () => {
    expect(translateErrorCode(translate, undefined, "fallback")).toBe("fallback");
});

it("does not treat prototype properties as codes", () => {
    expect(isErrorCode("toString")).toBe(false);
});

const errorCodeCases = [
    {
        err: new ServiceError("Failed", 200, "user_self_reset_forbidden"),
        expected: "user_self_reset_forbidden",
        name: "reads the code of a service error",
    },
    {
        err: new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
            data: { code: "group_in_use", message: "In use", status: "KO" },
            status: 409,
        } as AxiosResponse),
        expected: "group_in_use",
        name: "reads the code from the body of a rejected response",
    },
    {
        err: new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
            data: undefined,
            status: 500,
        } as AxiosResponse),
        expected: undefined,
        name: "returns undefined for a rejected response with no body",
    },
    {
        err: new AxiosError("Network Error", "ERR_NETWORK"),
        expected: undefined,
        name: "returns undefined for a request with no response",
    },
    {
        err: new Error("boom"),
        expected: undefined,
        name: "returns undefined for any other error",
    },
];

describe("getErrorCode", () => {
    for (const tc of errorCodeCases) {
        it(tc.name, () => {
            expect(getErrorCode(tc.err)).toBe(tc.expected);
        });
    }
});

const newCodeCases = [
    { code: "group_in_use", name: "translates group_in_use" },
    { code: "group_name_invalid", name: "translates group_name_invalid" },
    { code: "group_protected", name: "translates group_protected" },
    { code: "password_change_logout_incomplete", name: "translates password_change_logout_incomplete" },
    { code: "password_reset_logout_incomplete", name: "translates password_reset_logout_incomplete" },
    { code: "user_attribute_required", name: "translates user_attribute_required" },
    { code: "user_delete_incomplete", name: "translates user_delete_incomplete" },
    { code: "user_display_name_invalid", name: "translates user_display_name_invalid" },
    { code: "user_email_multiple", name: "translates user_email_multiple" },
    { code: "user_invalid", name: "translates user_invalid" },
    { code: "user_no_email", name: "translates user_no_email" },
    { code: "user_password_change_logout_incomplete", name: "translates user_password_change_logout_incomplete" },
    { code: "user_self_delete_forbidden", name: "translates user_self_delete_forbidden" },
    { code: "user_self_demote_forbidden", name: "translates user_self_demote_forbidden" },
    { code: "user_self_logout_forbidden", name: "translates user_self_logout_forbidden" },
    { code: "user_self_password_change_forbidden", name: "translates user_self_password_change_forbidden" },
    { code: "user_self_reset_forbidden", name: "translates user_self_reset_forbidden" },
    { code: "user_sessions_logout_incomplete", name: "translates user_sessions_logout_incomplete" },
    { code: "user_username_invalid", name: "translates user_username_invalid" },
];

describe("codes added for user and group management", () => {
    for (const tc of newCodeCases) {
        it(tc.name, () => {
            expect(isErrorCode(tc.code)).toBe(true);
            expect(translateErrorCode(translate, tc.code, "fallback")).not.toBe("fallback");
        });
    }
});

it("covers exactly the error codes the backend can return", () => {
    const source = readFileSync(
        resolve(import.meta.dirname, "../../../internal/middlewares/error_messages.go"),
        "utf8",
    );

    const declared = source.split("// ErrorMessages is every ErrorMessage returned by the API.")[0];
    const backend = [...declared.matchAll(/ErrorMessage\{Code: "([a-z_]+)"/g)].map((match) => match[1]).sort();

    expect(backend.length).toBeGreaterThan(50);
    expect(Object.keys(ErrorCodeTranslationKeys).sort()).toEqual(backend);
});
