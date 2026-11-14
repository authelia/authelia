// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import axios, { AxiosError, AxiosResponse } from "axios";

import AdminElevationContextProvider, { AdminElevationContextValue } from "@contexts/AdminElevationContext";
import { useAdminElevation } from "@hooks/AdminSessionElevation";
import {
    AdminElevationFailedError,
    AdminSessionElevation,
    deleteAdminSessionElevation,
    generateAdminSessionElevation,
    getAdminSessionElevation,
    withAdminElevation,
} from "@services/AdminSessionElevation";
import { getUserInfo } from "@services/UserInfo";
import { getUserSessionElevation } from "@services/UserSessionElevation";

const mocks = vi.hoisted(() => ({
    codeClosers: [] as ((_result: string) => void)[],
    createErrorNotification: vi.fn(),
    navigate: vi.fn(),
    real: new Set<string>(),
}));

vi.mock("axios", async (importOriginal) => {
    const actual = await importOriginal<typeof import("axios")>();

    return { ...actual, default: Object.assign(vi.fn(), { defaults: {} }) };
});

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@simplewebauthn/browser", () => ({
    browserSupportsWebAuthn: () => false,
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({ createErrorNotification: mocks.createErrorNotification }),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mocks.navigate,
}));

vi.mock("@constants/Routes", () => ({
    SettingsRoute: "/settings",
    SettingsTwoFactorAuthenticationSubRoute: "/two-factor-authentication",
}));

vi.mock("@services/UserInfo", () => ({
    getUserInfo: vi.fn(),
}));

vi.mock("@services/UserSessionElevation", () => ({
    deleteUserSessionElevation: vi.fn().mockResolvedValue(true),
    getUserSessionElevation: vi.fn(),
}));

vi.mock("@services/AdminSessionElevation", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/AdminSessionElevation")>()),
    deleteAdminSessionElevation: vi.fn(),
    generateAdminSessionElevation: vi.fn(),
    getAdminSessionElevation: vi.fn(),
}));

vi.mock("@views/Settings/Common/ReauthenticationDialog", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@views/Settings/Common/ReauthenticationDialog")>();

    return {
        default: (props: any) =>
            mocks.real.has("reauthentication") ? (
                <actual.default {...props} />
            ) : (
                <div data-testid="stub-reauthentication">
                    <button onClick={() => props.handleClosed(true, true)}>reauthentication-ok</button>
                    <button onClick={() => props.handleClosed(false, false)}>reauthentication-cancel</button>
                </div>
            ),
    };
});

vi.mock("@views/Settings/Common/SecondFactorDialog", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@views/Settings/Common/SecondFactorDialog")>();

    return {
        default: (props: any) =>
            mocks.real.has("second_factor") ? (
                <actual.default {...props} />
            ) : (
                <div data-testid="stub-second-factor" data-elevation={JSON.stringify(props.elevation)}>
                    <button onClick={() => props.handleClosed(true, true)}>second-factor-ok</button>
                    <button onClick={() => props.handleClosed(false, false)}>second-factor-cancel</button>
                </div>
            ),
    };
});

vi.mock("@views/Settings/Common/AdminElevationDialog", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@views/Settings/Common/AdminElevationDialog")>();

    return {
        default: (props: any) => {
            mocks.codeClosers.push(props.handleClosed);

            return mocks.real.has("code") ? (
                <actual.default {...props} />
            ) : (
                <div data-testid="stub-code">
                    <button onClick={() => props.handleClosed("ok")}>code-ok</button>
                    <button onClick={() => props.handleClosed("cancelled")}>code-cancel</button>
                    <button onClick={() => props.handleClosed("reauthentication")}>code-reauthentication</button>
                </div>
            );
        },
    };
});

const info = {
    display_name: "John",
    emails: ["john@example.com"],
    has_duo: false,
    has_mobile_app: false,
    has_totp: true,
    has_webauthn: false,
    method: 1,
};

function status(overrides: Partial<AdminSessionElevation> = {}): AdminSessionElevation {
    return {
        elevated: false,
        expires: 0,
        has_second_factor: true,
        reauthentication_methods: ["password"],
        require_reauthentication: false,
        second_factor: false,
        ...overrides,
    };
}

function forbidden(data: unknown) {
    return new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data: { data, status: "KO" },
        status: 403,
    } as AxiosResponse);
}

let context: AdminElevationContextValue;

const Consumer = function () {
    context = useAdminElevation();

    return (
        <>
            <div data-testid="elevated">{String(context.elevated)}</div>
            <div data-testid="expires-at">{context.expiresAt}</div>
        </>
    );
};

function renderProvider() {
    return render(
        <AdminElevationContextProvider>
            <Consumer />
        </AdminElevationContextProvider>,
    );
}

function statuses(...values: AdminSessionElevation[]) {
    const mock = vi.mocked(getAdminSessionElevation);

    for (const value of values) mock.mockResolvedValueOnce(value);
}

async function start() {
    let promise: Promise<boolean> = Promise.resolve(false);

    await act(async () => {
        promise = context.ensureElevated();
    });

    return { promise };
}

function click(text: string) {
    fireEvent.click(screen.getByText(text));
}

beforeEach(() => {
    vi.clearAllMocks();
    mocks.real.clear();
    mocks.codeClosers.length = 0;
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(getUserInfo).mockResolvedValue(info);
    vi.mocked(generateAdminSessionElevation).mockResolvedValue({ delete_id: "delete-id" });
    vi.mocked(getUserSessionElevation).mockResolvedValue({
        can_skip_second_factor: false,
        elevated: false,
        expires: 0,
        factor_knowledge: true,
        require_second_factor: false,
        require_second_factor_sessions: false,
        skip_second_factor: false,
    });
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
});

it("ensureElevated true without a dialog when already elevated and fresh", async () => {
    statuses(status({ elevated: true, expires: 60 }));
    renderProvider();

    await expect((await start()).promise).resolves.toBe(true);
    expect(screen.getByTestId("elevated")).toHaveTextContent("true");
    expect(screen.queryByTestId(/^stub-/)).not.toBeInTheDocument();
    expect(getUserInfo).toHaveBeenCalledTimes(1);
});

describe("false on cancel at each stage", () => {
    const testCases = [
        {
            button: "reauthentication-cancel",
            initial: status({ require_reauthentication: true }),
            name: "cancels at reauthentication",
        },
        {
            button: "second-factor-cancel",
            initial: status({ second_factor: true }),
            name: "cancels at the second factor",
        },
        { button: "code-cancel", initial: status(), name: "cancels at the code" },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            statuses(tc.initial);
            renderProvider();

            const { promise } = await start();
            click(tc.button);

            await expect(promise).resolves.toBe(false);
            expect(screen.queryByTestId(/^stub-/)).not.toBeInTheDocument();
            expect(screen.getByTestId("elevated")).toHaveTextContent("false");
        });
    }
});

it("opens the reauthentication dialog first when the status requires it", async () => {
    mocks.real.add("reauthentication");
    statuses(status({ reauthentication_methods: ["password"], require_reauthentication: true }));
    renderProvider();

    await start();

    await waitFor(() => expect(document.getElementById("reauthenticate-password-textfield")).toBeInTheDocument());
    expect(generateAdminSessionElevation).not.toHaveBeenCalled();
    expect(screen.queryByTestId("stub-code")).not.toBeInTheDocument();
});

it("offers the second factor methods when the status allows second_factor", async () => {
    mocks.real.add("reauthentication");
    statuses(status({ reauthentication_methods: ["password", "second_factor"], require_reauthentication: true }));
    renderProvider();

    await start();

    await waitFor(() => expect(screen.getByText("One-Time Password")).toBeInTheDocument());
    expect(screen.getByText("Password")).toBeInTheDocument();
    expect(generateAdminSessionElevation).not.toHaveBeenCalled();
});

it("skips reauthentication when the status does not require it", async () => {
    statuses(status());
    renderProvider();

    await start();

    expect(screen.getByTestId("stub-code")).toBeInTheDocument();
    expect(screen.queryByTestId("stub-reauthentication")).not.toBeInTheDocument();
});

it("asks for the code after reauthentication", async () => {
    statuses(status({ require_reauthentication: true }), status(), status({ elevated: true, expires: 60 }));
    renderProvider();

    const { promise } = await start();

    expect(screen.queryByTestId("stub-code")).not.toBeInTheDocument();
    click("reauthentication-ok");

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-ok");

    await expect(promise).resolves.toBe(true);
    await waitFor(() => expect(screen.getByTestId("elevated")).toHaveTextContent("true"));
});

it("returns to reauthentication when it lapsed before the code was accepted", async () => {
    mocks.real.add("code");
    vi.mocked(axios).mockResolvedValue({
        data: { data: { reauthentication: true }, status: "KO" },
        status: 403,
    });
    statuses(status(), status({ require_reauthentication: true }), status());
    renderProvider();

    const { promise } = await start();

    await waitFor(() => expect(document.getElementById("admin-elevation-one-time-code")).toBeInTheDocument());
    fireEvent.change(document.getElementById("admin-elevation-one-time-code")!, { target: { value: "ABC123" } });
    fireEvent.click(document.getElementById("admin-elevation-verify")!);

    await waitFor(() => expect(screen.getByTestId("stub-reauthentication")).toBeInTheDocument());
    expect(axios).toHaveBeenCalledWith(expect.objectContaining({ data: { otc: "ABC123" }, method: "PUT" }));
    click("reauthentication-ok");

    await waitFor(() => expect(generateAdminSessionElevation).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(document.getElementById("admin-elevation-cancel")).toBeInTheDocument());
    fireEvent.click(document.getElementById("admin-elevation-cancel")!);

    await expect(promise).resolves.toBe(false);
});

it("returns to reauthentication when the code step answers reauthentication", async () => {
    statuses(status(), status({ require_reauthentication: true }), status(), status({ elevated: true, expires: 60 }));
    renderProvider();

    const { promise } = await start();
    click("code-reauthentication");

    await waitFor(() => expect(screen.getByTestId("stub-reauthentication")).toBeInTheDocument());
    click("reauthentication-ok");

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-ok");

    await expect(promise).resolves.toBe(true);
});

it("returns to reauthentication when the final status requires it", async () => {
    statuses(
        status(),
        status({ elevated: true, expires: 60, require_reauthentication: true }),
        status({ elevated: true, expires: 60 }),
    );
    renderProvider();

    const { promise } = await start();
    click("code-ok");

    await waitFor(() => expect(screen.getByTestId("stub-reauthentication")).toBeInTheDocument());
    click("reauthentication-ok");

    await expect(promise).resolves.toBe(true);
    expect(getAdminSessionElevation).toHaveBeenCalledTimes(3);
});

it("reauthenticates without a code when the elevation is still valid", async () => {
    statuses(
        status({ elevated: true, expires: 60, require_reauthentication: true }),
        status({ elevated: true, expires: 60 }),
    );
    renderProvider();

    const { promise } = await start();
    click("reauthentication-ok");

    await expect(promise).resolves.toBe(true);
    expect(generateAdminSessionElevation).not.toHaveBeenCalled();
    expect(screen.queryByTestId("stub-code")).not.toBeInTheDocument();
});

it("opens the second factor dialog after reauthentication when the refreshed status still needs it", async () => {
    statuses(
        status({ require_reauthentication: true, second_factor: true }),
        status({ second_factor: true }),
        status(),
    );
    renderProvider();

    const { promise } = await start();
    click("reauthentication-ok");

    await waitFor(() => expect(screen.getByTestId("stub-second-factor")).toBeInTheDocument());
    expect(JSON.parse(screen.getByTestId("stub-second-factor").dataset.elevation!)).toEqual({
        can_skip_second_factor: false,
        elevated: false,
        expires: 0,
        factor_knowledge: true,
        require_second_factor: true,
        require_second_factor_sessions: false,
        skip_second_factor: false,
    });
    click("second-factor-ok");

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-cancel");

    await expect(promise).resolves.toBe(false);
});

it("shows the method chooser when identity_validation.elevated_session.require_second_factor is false", async () => {
    mocks.real.add("second_factor");
    statuses(status({ second_factor: true }));
    renderProvider();

    const { promise } = await start();

    await waitFor(() => expect(screen.getByText("One-Time Password")).toBeInTheDocument());
    expect(screen.getByText("Select a Method")).toBeInTheDocument();
    expect(getUserSessionElevation).not.toHaveBeenCalled();

    click("Cancel");

    await expect(promise).resolves.toBe(false);
});

it("never offers the email One-Time Code", async () => {
    mocks.real.add("second_factor");
    vi.mocked(getUserSessionElevation).mockResolvedValue({
        can_skip_second_factor: true,
        elevated: false,
        expires: 0,
        factor_knowledge: true,
        require_second_factor: true,
        require_second_factor_sessions: false,
        skip_second_factor: false,
    });
    statuses(status({ second_factor: true }));
    renderProvider();

    await start();

    await waitFor(() => expect(screen.getByText("One-Time Password")).toBeInTheDocument());
    expect(screen.queryByText("Email One-Time Code")).not.toBeInTheDocument();
});

describe("explains when no method is registered", () => {
    const testCases = [
        { action: () => click("Close"), name: "closes the explanation", navigates: false },
        {
            action: () => fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" }),
            name: "dismisses the explanation",
            navigates: false,
        },
        { action: () => click("Two-Factor Authentication"), name: "links to the registration", navigates: true },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            statuses(status({ has_second_factor: false, require_reauthentication: true, second_factor: true }));
            renderProvider();

            const { promise } = await start();

            await waitFor(() =>
                expect(
                    screen.getByText(
                        "A second factor must be registered before the administrator session can be verified",
                    ),
                ).toBeInTheDocument(),
            );
            expect(screen.queryByTestId(/^stub-/)).not.toBeInTheDocument();

            tc.action();

            await expect(promise).resolves.toBe(false);
            expect(screen.queryByTestId(/^stub-/)).not.toBeInTheDocument();

            if (tc.navigates) {
                expect(mocks.navigate).toHaveBeenCalledWith("/settings/two-factor-authentication");
            } else {
                expect(mocks.navigate).not.toHaveBeenCalled();
            }
        });
    }
});

it("goes from reauthentication straight to the code when the status does not ask for a second factor", async () => {
    statuses(
        status({ has_second_factor: false, require_reauthentication: true }),
        status({ has_second_factor: false }),
    );
    renderProvider();

    const { promise } = await start();
    click("reauthentication-ok");

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    expect(screen.queryByTestId("stub-second-factor")).not.toBeInTheDocument();
    expect(
        screen.queryByText("A second factor must be registered before the administrator session can be verified"),
    ).not.toBeInTheDocument();

    click("code-cancel");

    await expect(promise).resolves.toBe(false);
    expect(screen.queryByTestId("stub-second-factor")).not.toBeInTheDocument();
});

describe("a status refresh that fails cancels the flow with the error notification", () => {
    const testCases = [
        { action: null, initial: [], name: "fails on the first status" },
        {
            action: () => click("reauthentication-ok"),
            initial: [status({ require_reauthentication: true })],
            name: "fails after a stage",
        },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            statuses(...tc.initial);
            vi.mocked(getAdminSessionElevation).mockRejectedValue(new Error("status failed"));
            renderProvider();

            const { promise } = await start();

            if (tc.action) tc.action();

            await expect(promise).resolves.toBe(false);
            expect(mocks.createErrorNotification).toHaveBeenCalledWith(
                "Failed to get the administrator session elevation status",
            );
            expect(console.error).toHaveBeenCalledWith(new Error("status failed"));
        });
    }
});

it("shares one flow between concurrent requests", async () => {
    statuses(status());
    renderProvider();

    let first: Promise<boolean> = Promise.resolve(false);
    let second: Promise<boolean> = Promise.resolve(true);

    await act(async () => {
        first = context.ensureElevated();
        second = context.ensureElevated();
    });

    expect(second).toBe(first);
    click("code-cancel");

    await expect(first).resolves.toBe(false);
    expect(getAdminSessionElevation).toHaveBeenCalledTimes(1);
});

it("expiry flips the state with fake timers", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    statuses(status({ elevated: true, expires: 60 }));
    renderProvider();

    await act(async () => {
        await context.refresh();
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");

    await act(async () => {
        await vi.advanceTimersByTimeAsync(59_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");

    await act(async () => {
        await vi.advanceTimersByTimeAsync(1_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("false");
});

it("expiry beyond the maximum timer delay neither fires early nor requests the status again", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    statuses(status({ elevated: true, expires: 30 * 86_400 }));
    renderProvider();

    await act(async () => {
        await context.refresh();
    });

    await act(async () => {
        await vi.advanceTimersByTimeAsync(1_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");
    expect(context.lapses).toBe(0);

    await act(async () => {
        await vi.advanceTimersByTimeAsync(30 * 86_400_000 - 2_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");
    expect(context.lapses).toBe(0);

    await act(async () => {
        await vi.advanceTimersByTimeAsync(1_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("false");
    expect(context.lapses).toBe(1);
    expect(getAdminSessionElevation).toHaveBeenCalledTimes(1);
});

it("exposes the expiry time while elevated and clears it on expiry, cancel and end", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date(1_000_000));
    statuses(status({ elevated: true, expires: 60 }));
    vi.mocked(deleteAdminSessionElevation).mockResolvedValue(undefined);
    renderProvider();

    expect(screen.getByTestId("expires-at")).toHaveTextContent("0");

    await act(async () => {
        await context.refresh();
    });

    expect(Number(screen.getByTestId("expires-at").textContent)).toBeGreaterThanOrEqual(1_060_000);
    expect(Number(screen.getByTestId("expires-at").textContent)).toBeLessThan(1_061_000);

    await act(async () => {
        await vi.advanceTimersByTimeAsync(60_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("false");
    expect(screen.getByTestId("expires-at")).toHaveTextContent("0");
    expect(context.lapses).toBe(1);

    statuses(status({ elevated: true, expires: 60 }));

    await act(async () => {
        await context.refresh();
    });

    expect(screen.getByTestId("expires-at")).not.toHaveTextContent(/^0$/);

    await act(async () => {
        await context.endSession();
    });

    expect(screen.getByTestId("expires-at")).toHaveTextContent("0");

    statuses(status({ elevated: true, expires: 60 }));

    await act(async () => {
        await context.refresh();
    });

    statuses(status({ require_reauthentication: true }));

    const { promise } = await start();

    click("reauthentication-cancel");

    await expect(promise).resolves.toBe(false);
    expect(screen.getByTestId("expires-at")).toHaveTextContent("0");
});

it("logs a refresh that fails", async () => {
    const err = new Error("status failed");
    vi.mocked(getAdminSessionElevation).mockRejectedValue(err);
    renderProvider();

    await act(async () => {
        await context.refresh();
    });

    expect(console.error).toHaveBeenCalledWith(err);
    expect(screen.getByTestId("elevated")).toHaveTextContent("false");
});

it("end session calls the service", async () => {
    statuses(status({ elevated: true, expires: 60 }));
    vi.mocked(deleteAdminSessionElevation).mockResolvedValue(undefined);
    renderProvider();

    await act(async () => {
        await context.refresh();
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");

    await act(async () => {
        await expect(context.endSession()).resolves.toBe(true);
    });

    expect(deleteAdminSessionElevation).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("elevated")).toHaveTextContent("false");
});

it("notifies when ending the session fails", async () => {
    statuses(status({ elevated: true, expires: 60 }));
    vi.mocked(deleteAdminSessionElevation).mockRejectedValue(new Error("delete failed"));
    renderProvider();

    await act(async () => {
        await context.refresh();
    });

    await act(async () => {
        await expect(context.endSession()).resolves.toBe(false);
    });

    expect(mocks.createErrorNotification).toHaveBeenCalledWith("Failed to end the administrator session");
    expect(screen.getByTestId("elevated")).toHaveTextContent("true");
});

it("rejects an admin request with the original error when the prompt is cancelled", async () => {
    statuses(status());
    renderProvider();

    const err = forbidden({ admin_elevation: true });
    const request = vi.fn().mockRejectedValue(err);
    let promise: Promise<unknown> = Promise.resolve();

    await act(async () => {
        promise = withAdminElevation(request);
    });

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-cancel");

    await expect(promise).rejects.toBe(err);
    expect(request).toHaveBeenCalledOnce();
    expect(mocks.createErrorNotification).not.toHaveBeenCalled();
});

it("rejects an admin request as already notified when the status fails", async () => {
    vi.mocked(getAdminSessionElevation).mockRejectedValue(new Error("status failed"));
    renderProvider();

    const request = vi.fn().mockRejectedValue(forbidden({ admin_elevation: true }));
    let promise: Promise<unknown> = Promise.resolve();

    await act(async () => {
        promise = withAdminElevation(request).catch((err: unknown) => err);
    });

    await expect(promise).resolves.toBeInstanceOf(AdminElevationFailedError);
    expect(request).toHaveBeenCalledOnce();
    expect(mocks.createErrorNotification).toHaveBeenCalledOnce();
    expect(mocks.createErrorNotification).toHaveBeenCalledWith(
        "Failed to get the administrator session elevation status",
    );
});

it("prompts for an admin request that needs the elevation and stops after unmounting", async () => {
    statuses(status(), status({ elevated: true, expires: 60 }));
    const { unmount } = renderProvider();

    const request = vi
        .fn()
        .mockRejectedValueOnce(forbidden({ admin_elevation: true }))
        .mockResolvedValueOnce("result");

    let promise: Promise<unknown> = Promise.resolve();

    await act(async () => {
        promise = withAdminElevation(request);
    });

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-ok");

    await expect(promise).resolves.toBe("result");
    expect(request).toHaveBeenCalledTimes(2);

    unmount();

    const err = forbidden({ admin_elevation: true });
    await expect(withAdminElevation(vi.fn().mockRejectedValue(err))).rejects.toBe(err);
    expect(getAdminSessionElevation).toHaveBeenCalledTimes(2);
});

it("prompts again for a later admin request after a cancelled elevation", async () => {
    statuses(status(), status(), status({ elevated: true, expires: 60 }));
    renderProvider();

    const err = forbidden({ admin_elevation: true });
    const first = vi.fn().mockRejectedValue(err);
    let cancelled: Promise<unknown> = Promise.resolve();

    await act(async () => {
        cancelled = withAdminElevation(first);
    });

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-cancel");

    await expect(cancelled).rejects.toBe(err);
    await waitFor(() => expect(screen.queryByTestId("stub-code")).not.toBeInTheDocument());

    const second = vi.fn().mockRejectedValueOnce(err).mockResolvedValueOnce("result");
    let later: Promise<unknown> = Promise.resolve();

    await act(async () => {
        later = withAdminElevation(second);
    });

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());
    click("code-ok");

    await expect(later).resolves.toBe("result");
    expect(second).toHaveBeenCalledTimes(2);
    expect(getAdminSessionElevation).toHaveBeenCalledTimes(3);
});

it("cancels an open prompt when the provider unmounts", async () => {
    statuses(status());
    const { unmount } = renderProvider();

    const { promise } = await start();

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());

    unmount();

    await expect(promise).resolves.toBe(false);
});

it("keeps a newer prompt open when an older prompt settles late", async () => {
    statuses(status(), status());
    renderProvider();

    const first = await start();

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());

    const stale = mocks.codeClosers[0];

    click("code-cancel");

    await expect(first.promise).resolves.toBe(false);
    await waitFor(() => expect(screen.queryByTestId("stub-code")).not.toBeInTheDocument());

    await start();

    await waitFor(() => expect(screen.getByTestId("stub-code")).toBeInTheDocument());

    act(() => stale("ok"));

    expect(screen.getByTestId("stub-code")).toBeInTheDocument();
});

it("ignores a status response that a later load superseded", async () => {
    let resolveSlow: (value: AdminSessionElevation) => void = () => {};

    vi.mocked(getAdminSessionElevation).mockImplementationOnce(
        () => new Promise<AdminSessionElevation>((resolve) => (resolveSlow = resolve)),
    );
    statuses(status({ elevated: true, expires: 60 }));
    renderProvider();

    let slow: Promise<void> = Promise.resolve();

    await act(async () => {
        slow = context.refresh();
        await context.refresh();
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");

    await act(async () => {
        resolveSlow(status());
        await slow;
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("true");
});

it("ignores a status response that was pending when the session ended", async () => {
    let resolveSlow: (value: AdminSessionElevation) => void = () => {};

    vi.mocked(getAdminSessionElevation).mockImplementationOnce(
        () => new Promise<AdminSessionElevation>((resolve) => (resolveSlow = resolve)),
    );
    vi.mocked(deleteAdminSessionElevation).mockResolvedValue(undefined);
    renderProvider();

    let slow: Promise<void> = Promise.resolve();

    await act(async () => {
        slow = context.refresh();
        await context.endSession();
    });

    await act(async () => {
        resolveSlow(status({ elevated: true, expires: 60 }));
        await slow;
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("false");
});

it("prompts for an admin request that needs only a second factor", async () => {
    statuses(status({ second_factor: true }), status({ elevated: true, expires: 60 }));
    renderProvider();

    const request = vi
        .fn()
        .mockRejectedValueOnce(forbidden({ second_factor: true }))
        .mockResolvedValueOnce("result");

    let promise: Promise<unknown> = Promise.resolve();

    await act(async () => {
        promise = withAdminElevation(request);
    });

    await waitFor(() => expect(screen.getByTestId("stub-second-factor")).toBeInTheDocument());
    click("second-factor-ok");

    await expect(promise).resolves.toBe("result");
    expect(request).toHaveBeenCalledTimes(2);
});

it("acts on the newer status when an older status arrives after it", async () => {
    let resolveOlder: (_value: AdminSessionElevation) => void = () => undefined;

    vi.mocked(getAdminSessionElevation).mockImplementationOnce(
        () => new Promise<AdminSessionElevation>((resolve) => (resolveOlder = resolve)),
    );
    statuses(status({ elevated: true, expires: 60 }), status({ elevated: true, expires: 60 }));

    renderProvider();

    const { promise } = await start();

    await act(async () => {
        await context.refresh();
    });

    await act(async () => {
        resolveOlder(status());
    });

    await expect(promise).resolves.toBe(true);
    expect(screen.queryByTestId("stub-code")).not.toBeInTheDocument();
    expect(screen.getByTestId("elevated")).toHaveTextContent("true");
});

it("verifies again when the elevation lapses while the user is loading", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });

    let resolveInfo: (_value: typeof info) => void = () => undefined;

    vi.mocked(getUserInfo).mockReturnValueOnce(new Promise((resolve) => (resolveInfo = resolve)));
    statuses(status({ elevated: true, expires: 1 }), status(), status({ elevated: true, expires: 60 }));

    renderProvider();

    const { promise } = await start();

    await act(async () => {
        await vi.advanceTimersByTimeAsync(1_000);
    });

    expect(screen.getByTestId("elevated")).toHaveTextContent("false");

    await act(async () => {
        resolveInfo(info);
    });

    expect(await screen.findByTestId("stub-code")).toBeInTheDocument();

    click("code-ok");

    await expect(promise).resolves.toBe(true);
});

it("cancels an elevation that is still loading when unmounted", async () => {
    let resolveInfo: (_value: typeof info) => void = () => undefined;

    vi.mocked(getUserInfo).mockReturnValueOnce(new Promise((resolve) => (resolveInfo = resolve)));
    statuses(status());

    const { unmount } = renderProvider();

    const { promise } = await start();

    unmount();

    await act(async () => {
        resolveInfo(info);
    });

    await expect(promise).resolves.toBe(false);
});
