// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import axios, { AxiosError, AxiosResponse } from "axios";

import {
    deleteAdminSessionElevation,
    generateAdminSessionElevation,
    getAdminElevationForbidden,
    getAdminSessionElevation,
    isAdminElevationRequired,
    setAdminElevationHandler,
    verifyAdminSessionElevation,
    withAdminElevation,
} from "@services/AdminSessionElevation";
import { validateStatusOneTimeCode } from "@services/Api";
import { DeleteWithOptionalResponse, Get, PostWithOptionalResponse } from "@services/Client";
import { RateLimitedError } from "@services/RateLimit";

vi.mock("axios", async (importOriginal) => {
    const actual = await importOriginal<typeof import("axios")>();

    return { ...actual, default: vi.fn() };
});

vi.mock("@services/Api", () => ({
    AdminSessionElevationPath: "/api/admin/session/elevation",
    validateStatusOneTimeCode: vi.fn(),
}));

vi.mock("@services/Client", () => ({
    DeleteWithOptionalResponse: vi.fn(),
    Get: vi.fn(),
    PostWithOptionalResponse: vi.fn(),
}));

function forbidden(data: unknown, status = 403) {
    return new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data,
        status,
    } as AxiosResponse);
}

beforeEach(() => {
    vi.clearAllMocks();
    setAdminElevationHandler(undefined);
});

it("gets the administrator session elevation", async () => {
    const status = {
        elevated: true,
        expires: 60,
        has_second_factor: true,
        reauthentication_methods: ["password"],
        require_reauthentication: false,
        second_factor: false,
    };
    vi.mocked(Get).mockResolvedValue(status);

    await expect(getAdminSessionElevation()).resolves.toEqual(status);
    expect(Get).toHaveBeenCalledWith("/api/admin/session/elevation");
});

it("generates the administrator session elevation code", async () => {
    vi.mocked(PostWithOptionalResponse).mockResolvedValue({ delete_id: "abc" });

    await expect(generateAdminSessionElevation()).resolves.toEqual({ delete_id: "abc" });
    expect(PostWithOptionalResponse).toHaveBeenCalledWith("/api/admin/session/elevation");
});

it("propagates a rate limit from the generation", async () => {
    vi.mocked(PostWithOptionalResponse).mockRejectedValue(new RateLimitedError(5));

    await expect(generateAdminSessionElevation()).rejects.toBeInstanceOf(RateLimitedError);
});

it("deletes the administrator session elevation", async () => {
    vi.mocked(DeleteWithOptionalResponse).mockResolvedValue(undefined);

    await expect(deleteAdminSessionElevation()).resolves.toBeUndefined();
    expect(DeleteWithOptionalResponse).toHaveBeenCalledWith("/api/admin/session/elevation");
});

it("sends the code alone in the verification body", async () => {
    vi.mocked(axios).mockResolvedValue({ data: { status: "OK" }, status: 200 });

    await verifyAdminSessionElevation("ABC123");

    expect(axios).toHaveBeenCalledWith({
        data: { otc: "ABC123" },
        method: "PUT",
        url: "/api/admin/session/elevation",
        validateStatus: validateStatusOneTimeCode,
    });
    expect(vi.mocked(axios).mock.calls[0][0]).toHaveProperty("data", { otc: "ABC123" });
});

describe("verifyAdminSessionElevation", () => {
    const testCases = [
        { expected: "ok", name: "accepts the code", response: { data: { status: "OK" }, status: 200 } },
        {
            expected: "invalid",
            name: "is invalid when the status is OK but the body is not",
            response: { data: { message: "x", status: "KO" }, status: 200 },
        },
        {
            expected: "invalid",
            name: "is invalid on a 403 with a plain body",
            response: { data: { message: "Operation failed", status: "KO" }, status: 403 },
        },
        {
            expected: "reauthentication",
            name: "asks for reauthentication on a 403 with reauthentication",
            response: {
                data: {
                    data: { admin_elevation: false, first_factor: false, reauthentication: true, second_factor: false },
                    status: "KO",
                },
                status: 403,
            },
        },
        {
            expected: "second_factor",
            name: "asks for a second factor on a 403 with second_factor",
            response: {
                data: {
                    data: { admin_elevation: false, first_factor: false, reauthentication: false, second_factor: true },
                    status: "KO",
                },
                status: 403,
            },
        },
        {
            expected: "invalid",
            name: "is invalid on a 403 with neither key",
            response: {
                data: {
                    data: { admin_elevation: true, first_factor: false, reauthentication: false, second_factor: false },
                    status: "KO",
                },
                status: 403,
            },
        },
        {
            expected: "invalid",
            name: "is invalid on a 401 with a data body",
            response: { data: { data: { reauthentication: true }, status: "KO" }, status: 401 },
        },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            vi.mocked(axios).mockResolvedValue(tc.response);

            await expect(verifyAdminSessionElevation("ABC123")).resolves.toBe(tc.expected);
        });
    }

    it("propagates a rate limit", async () => {
        vi.mocked(axios).mockRejectedValue(new RateLimitedError(5));

        await expect(verifyAdminSessionElevation("ABC123")).rejects.toBeInstanceOf(RateLimitedError);
    });
});

describe("getAdminElevationForbidden", () => {
    const body = { admin_elevation: true, first_factor: false, reauthentication: false, second_factor: false };

    const testCases = [
        { err: new Error("x"), expected: undefined, name: "ignores an error that is not from axios" },
        {
            err: new AxiosError("Network Error", "ERR_NETWORK"),
            expected: undefined,
            name: "ignores an axios error without a response",
        },
        { err: forbidden({ data: body }, 401), expected: undefined, name: "ignores a status other than 403" },
        { err: forbidden(undefined), expected: undefined, name: "returns nothing for a 403 without a body" },
        {
            err: forbidden({ message: "x", status: "KO" }),
            expected: undefined,
            name: "returns nothing for a 403 without data",
        },
        { err: forbidden({ data: body, status: "KO" }), expected: body, name: "returns the data of a 403" },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(getAdminElevationForbidden(tc.err)).toEqual(tc.expected);
        });
    }
});

describe("isAdminElevationRequired", () => {
    const testCases = [
        { err: new Error("x"), expected: false, name: "is false for an error that is not from axios" },
        { err: forbidden({ data: {}, status: "KO" }), expected: false, name: "is false for a 403 without a flag" },
        {
            err: forbidden({ data: { second_factor: true }, status: "KO" }),
            expected: false,
            name: "is false for a 403 asking only for a second factor",
        },
        {
            err: forbidden({ data: { admin_elevation: true }, status: "KO" }),
            expected: true,
            name: "is true for a 403 asking for the elevation",
        },
        {
            err: forbidden({ data: { reauthentication: true }, status: "KO" }),
            expected: true,
            name: "is true for a 403 asking for reauthentication",
        },
    ];

    for (const tc of testCases) {
        it(tc.name, () => {
            expect(isAdminElevationRequired(tc.err)).toBe(tc.expected);
        });
    }
});

describe("withAdminElevation", () => {
    const elevation = { data: { admin_elevation: true }, status: "KO" };
    const reauthentication = { data: { reauthentication: true }, status: "KO" };

    it("returns the result without asking for elevation", async () => {
        const handler = vi.fn();
        setAdminElevationHandler(handler);
        const request = vi.fn().mockResolvedValue("result");

        await expect(withAdminElevation(request)).resolves.toBe("result");
        expect(request).toHaveBeenCalledTimes(1);
        expect(handler).not.toHaveBeenCalled();
    });

    const retryCases = [
        { body: elevation, name: "retries once after the elevation is obtained" },
        { body: reauthentication, name: "retries once after reauthentication" },
    ];

    for (const tc of retryCases) {
        it(tc.name, async () => {
            const handler = vi.fn().mockResolvedValue(true);
            setAdminElevationHandler(handler);
            const request = vi.fn().mockRejectedValueOnce(forbidden(tc.body)).mockResolvedValueOnce("result");

            await expect(withAdminElevation(request)).resolves.toBe("result");
            expect(handler).toHaveBeenCalledTimes(1);
            expect(request).toHaveBeenCalledTimes(2);
        });
    }

    it("rejects with the original error when the elevation is cancelled", async () => {
        setAdminElevationHandler(vi.fn().mockResolvedValue(false));
        const err = forbidden(elevation);
        const request = vi.fn().mockRejectedValue(err);

        await expect(withAdminElevation(request)).rejects.toBe(err);
        expect(request).toHaveBeenCalledTimes(1);
    });

    it("does not retry a second 403", async () => {
        const handler = vi.fn().mockResolvedValue(true);
        setAdminElevationHandler(handler);
        const second = forbidden(elevation);
        const request = vi.fn().mockRejectedValueOnce(forbidden(elevation)).mockRejectedValueOnce(second);

        await expect(withAdminElevation(request)).rejects.toBe(second);
        expect(handler).toHaveBeenCalledTimes(1);
        expect(request).toHaveBeenCalledTimes(2);
    });

    it("passes a 403 with neither key to the caller", async () => {
        const handler = vi.fn();
        setAdminElevationHandler(handler);
        const err = forbidden({ code: "user_self_reset_forbidden", message: "x", status: "KO" });
        const request = vi.fn().mockRejectedValue(err);

        await expect(withAdminElevation(request)).rejects.toBe(err);
        expect(handler).not.toHaveBeenCalled();
        expect(request).toHaveBeenCalledTimes(1);
    });

    it("passes the error to the caller when no handler is registered", async () => {
        const err = forbidden(elevation);
        const request = vi.fn().mockRejectedValue(err);

        await expect(withAdminElevation(request)).rejects.toBe(err);
        expect(request).toHaveBeenCalledTimes(1);
    });
});
