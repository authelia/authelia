// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { parseSearch, stringifySearch } from "@root/router/Search";

describe("parseSearch", () => {
    it("keeps numeric and boolean looking values as strings", () => {
        expect(parseSearch("?flow_id=123&remember=true&n=null")).toEqual({
            flow_id: "123",
            n: "null",
            remember: "true",
        });
    });

    it("keeps empty values", () => {
        expect(parseSearch("?flow=&rd=")).toEqual({ flow: "", rd: "" });
    });

    it("decodes encoded values", () => {
        expect(parseSearch("?rd=https%3A%2F%2Fapp.example.com%2F%3Fa%3D1%26b%3D2")).toEqual({
            rd: "https://app.example.com/?a=1&b=2",
        });
    });

    it("keeps the first value of a repeated key", () => {
        expect(parseSearch("?rd=first&rd=second")).toEqual({ rd: "first" });
    });

    it("returns an empty object without a search", () => {
        expect(parseSearch("")).toEqual({});
        expect(parseSearch("?")).toEqual({});
    });
});

describe("stringifySearch", () => {
    it("writes values without JSON quoting", () => {
        expect(stringifySearch({ flow_id: "123", user_code: "ABCD-EFGH" })).toBe("?flow_id=123&user_code=ABCD-EFGH");
    });

    it("encodes values", () => {
        expect(stringifySearch({ rd: "https://app.example.com/?a=1&b=2" })).toBe(
            "?rd=https%3A%2F%2Fapp.example.com%2F%3Fa%3D1%26b%3D2",
        );
    });

    it("omits undefined and null values but keeps empty strings", () => {
        expect(stringifySearch({ a: undefined, b: null, c: "" })).toBe("?c=");
    });

    it("returns an empty string without values", () => {
        expect(stringifySearch({})).toBe("");
    });

    it("round trips with parseSearch", () => {
        const search = "?rd=https%3A%2F%2Fapp.example.com%2F&rm=GET&flow=openid_connect&flow_id=42&subflow=";

        expect(stringifySearch(parseSearch(search))).toBe(search);
    });
});
