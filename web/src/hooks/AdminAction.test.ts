// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, renderHook } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { useAdminAction } from "@hooks/AdminAction";
import { AdminElevationFailedError } from "@services/AdminSessionElevation";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

const mockCreateError = vi.fn();
const mockCreateInfo = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createInfoNotification: mockCreateInfo,
    }),
}));

function failed(data: unknown, status = 403) {
    return new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data,
        status,
    } as AxiosResponse);
}

beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    mockCreateError.mockReset();
    mockCreateInfo.mockReset();
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("is not pending before an action runs", () => {
    const { result } = renderHook(() => useAdminAction());

    expect(result.current.pending).toBe(false);
});

it("stays pending until the action settles and ignores a call made meanwhile", async () => {
    let finish: () => void = () => undefined;
    const first = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
    const second = vi.fn(() => Promise.resolve());

    const { result } = renderHook(() => useAdminAction());

    let running: Promise<void> = Promise.resolve();

    act(() => {
        running = result.current.run(first, "Fallback");
    });

    expect(result.current.pending).toBe(true);

    await act(async () => {
        await result.current.run(second, "Fallback");
    });

    expect(second).not.toHaveBeenCalled();
    expect(result.current.pending).toBe(true);

    await act(async () => {
        finish();
        await running;
    });

    expect(first).toHaveBeenCalledOnce();
    expect(result.current.pending).toBe(false);
    expect(mockCreateError).not.toHaveBeenCalled();
    expect(mockCreateInfo).not.toHaveBeenCalled();

    await act(async () => {
        await result.current.run(second, "Fallback");
    });

    expect(second).toHaveBeenCalledOnce();
});

const failureCases = [
    {
        err: new Error("boom"),
        error: "Fallback",
        info: undefined,
        name: "notifies the fallback when the failure has no code",
    },
    {
        err: failed({ code: "user_not_found", status: "KO" }, 404),
        error: "User not found",
        info: undefined,
        name: "notifies the translated message of the error code",
    },
    {
        err: failed({ data: { admin_elevation: true }, status: "KO" }),
        error: undefined,
        info: "The administrator session was not verified so no changes were made",
        name: "notifies quietly when the elevation was not obtained",
    },
    {
        err: failed({ data: { reauthentication: true }, status: "KO" }),
        error: undefined,
        info: "The administrator session was not verified so no changes were made",
        name: "notifies quietly when the reauthentication was not completed",
    },
    {
        err: new AdminElevationFailedError(),
        error: undefined,
        info: undefined,
        name: "does not notify again when obtaining the elevation failed",
    },
];

describe("failures", () => {
    for (const tc of failureCases) {
        it(tc.name, async () => {
            const { result } = renderHook(() => useAdminAction());

            await act(async () => {
                await result.current.run(() => Promise.reject(tc.err), "Fallback");
            });

            expect(result.current.pending).toBe(false);

            if (tc.error) {
                expect(mockCreateError).toHaveBeenCalledWith(tc.error);
            } else {
                expect(mockCreateError).not.toHaveBeenCalled();
            }

            if (tc.info) {
                expect(mockCreateInfo).toHaveBeenCalledWith(tc.info);
            } else {
                expect(mockCreateInfo).not.toHaveBeenCalled();
            }
        });
    }
});
