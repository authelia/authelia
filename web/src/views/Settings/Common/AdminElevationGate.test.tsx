// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import AdminElevationContextProvider from "@contexts/AdminElevationContext";
import {
    AdminSessionElevation,
    deleteAdminSessionElevation,
    generateAdminSessionElevation,
    getAdminSessionElevation,
    verifyAdminSessionElevation,
    withAdminElevation,
} from "@services/AdminSessionElevation";
import { Get, PostWithOptionalResponse, PostWithWarning } from "@services/Client";
import { getUserInfo } from "@services/UserInfo";
import { createQueryWrapper } from "@utils/Testing";
import AdminElevationGate from "@views/Settings/Common/AdminElevationGate";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
    createInfoNotification: vi.fn(),
    createSuccessNotification: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string, opts?: any) => opts?.defaultValue ?? key }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
        createInfoNotification: mocks.createInfoNotification,
        createSuccessNotification: mocks.createSuccessNotification,
    }),
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => vi.fn(),
}));

vi.mock("@services/UserInfo", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/UserInfo")>()),
    getUserInfo: vi.fn(),
}));

vi.mock("@services/Client", () => ({
    DeleteWithOptionalResponse: vi.fn(),
    DeleteWithWarning: vi.fn(),
    Get: vi.fn(),
    PatchWithOptionalResponse: vi.fn(),
    PostWithOptionalResponse: vi.fn(),
    PostWithWarning: vi.fn(),
}));

vi.mock("@services/UserSessionElevation", () => ({
    deleteUserSessionElevation: vi.fn().mockResolvedValue(true),
}));

vi.mock("@services/AdminSessionElevation", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/AdminSessionElevation")>()),
    deleteAdminSessionElevation: vi.fn(),
    generateAdminSessionElevation: vi.fn(),
    getAdminSessionElevation: vi.fn(),
    verifyAdminSessionElevation: vi.fn(),
}));

function status(elevated: boolean, expires = 300): AdminSessionElevation {
    return {
        elevated,
        expires: elevated ? expires : 0,
        has_second_factor: true,
        reauthentication_methods: ["password"],
        require_reauthentication: false,
        second_factor: false,
    };
}

const metadata = {
    required_attributes: ["username", "password"],
    supported_attributes: { password: { type: "password" }, username: { type: "text" } },
};

const users = [
    { display_name: "John", has_duo: false, has_totp: true, has_webauthn: false, mail: [], username: "john" },
];

function forbidden(data: object = { admin_elevation: true }) {
    return new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data: { data, status: "KO" },
        status: 403,
    } as AxiosResponse);
}

function byId(id: string) {
    return document.getElementById(id) as HTMLInputElement;
}

async function renderGate(children = <div data-testid="admin-content" />) {
    await act(async () => {
        render(
            <AdminElevationContextProvider>
                <AdminElevationGate>{children}</AdminElevationGate>
            </AdminElevationContextProvider>,
            { wrapper: createQueryWrapper() },
        );
    });
}

async function openNewUserDialog() {
    await renderGate(<UserManagementView />);

    await waitFor(() => expect(byId("user-management-add")).toBeInTheDocument());
    fireEvent.click(byId("user-management-add"));

    await waitFor(() => expect(byId("new-user-username")).toBeInTheDocument());
    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });
}

function expectValuesKept() {
    expect(byId("new-user-dialog")).toBeInTheDocument();
    expect(byId("new-user-username").value).toBe("jane");
    expect(byId("new-user-password").value).toBe("secret");
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getAdminSessionElevation).mockReset();
    vi.mocked(PostWithOptionalResponse).mockReset();
    vi.mocked(PostWithWarning).mockReset();
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(getUserInfo).mockResolvedValue({
        display_name: "John",
        emails: [],
        has_duo: false,
        has_mobile_app: false,
        has_totp: true,
        has_webauthn: false,
        method: 1,
    });
    vi.mocked(deleteAdminSessionElevation).mockResolvedValue(undefined);
    vi.mocked(generateAdminSessionElevation).mockResolvedValue({ delete_id: "delete-id" });
    vi.mocked(verifyAdminSessionElevation).mockResolvedValue("ok");
    vi.mocked(Get).mockImplementation(async (path: string) => {
        if (path.endsWith("/user-fields")) return metadata;
        if (path.endsWith("/api/state")) return { authentication_level: 2, factor_knowledge: true, username: "admin" };

        return users;
    });
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
});

async function advance(ms: number) {
    await act(async () => {
        await vi.advanceTimersByTimeAsync(ms);
    });
}

it("locked panel, then children", async () => {
    vi.mocked(getAdminSessionElevation).mockResolvedValueOnce(status(false)).mockResolvedValueOnce(status(true));

    await renderGate();

    expect(byId("admin-elevation-locked")).toBeInTheDocument();
    expect(screen.getByText("Administrative actions require a verified administrator session")).toBeInTheDocument();
    expect(screen.queryByTestId("admin-content")).not.toBeInTheDocument();

    await act(async () => {
        fireEvent.click(byId("admin-elevation-start"));
    });

    await waitFor(() => expect(screen.getByTestId("admin-content")).toBeInTheDocument());
    expect(byId("admin-elevation-locked")).not.toBeInTheDocument();
});

it("renders the children at once when the session is already elevated", async () => {
    vi.mocked(getAdminSessionElevation).mockResolvedValue(status(true));

    await renderGate();

    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
    expect(screen.getByText("The administrator session is verified")).toBeInTheDocument();
});

it("shows End administrator session only while elevated", async () => {
    vi.mocked(getAdminSessionElevation).mockResolvedValueOnce(status(false)).mockResolvedValueOnce(status(true));

    await renderGate();

    expect(byId("admin-elevation-end")).not.toBeInTheDocument();

    await act(async () => {
        fireEvent.click(byId("admin-elevation-start"));
    });

    await waitFor(() => expect(byId("admin-elevation-end")).toBeInTheDocument());
    expect(byId("admin-elevation-end")).toHaveTextContent("End administrator session");
});

it("ends the administrator session and locks again", async () => {
    vi.mocked(getAdminSessionElevation).mockResolvedValue(status(true));

    await renderGate();

    await act(async () => {
        fireEvent.click(byId("admin-elevation-end"));
    });

    expect(deleteAdminSessionElevation).toHaveBeenCalledTimes(1);
    expect(byId("admin-elevation-locked")).toBeInTheDocument();
    expect(screen.queryByTestId("admin-content")).not.toBeInTheDocument();
    expect(getUserInfo).not.toHaveBeenCalled();
    expect(byId("admin-elevation-one-time-code")).not.toBeInTheDocument();
});

it("stays unlocked when ending the session fails", async () => {
    vi.mocked(getAdminSessionElevation).mockResolvedValue(status(true));
    vi.mocked(deleteAdminSessionElevation).mockRejectedValue(new Error("delete failed"));

    await renderGate();

    await act(async () => {
        fireEvent.click(byId("admin-elevation-end"));
    });

    expect(mocks.createErrorNotification).toHaveBeenCalledWith("Failed to end the administrator session");
    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
    expect(byId("admin-elevation-end")).toBeInTheDocument();
});

it("keeps the children and prompts again when the elevation expires", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.mocked(getAdminSessionElevation).mockResolvedValueOnce(status(true, 1)).mockResolvedValue(status(false));

    await renderGate();
    await advance(1000);

    await waitFor(() => expect(byId("admin-elevation-one-time-code")).toBeInTheDocument());
    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
    expect(byId("admin-elevation-locked")).not.toBeInTheDocument();

    fireEvent.click(byId("admin-elevation-cancel"));

    await waitFor(() => expect(byId("admin-elevation-lapsed")).toBeInTheDocument());
    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
    expect(byId("admin-elevation-end")).not.toBeInTheDocument();
});

it("verifies again from the lapsed notice", async () => {
    vi.mocked(getAdminSessionElevation)
        .mockResolvedValueOnce(status(true, 1))
        .mockResolvedValueOnce(status(false))
        .mockResolvedValueOnce(status(true));

    vi.useFakeTimers({ shouldAdvanceTime: true });

    await renderGate();
    await advance(1000);

    await waitFor(() => expect(byId("admin-elevation-cancel")).toBeInTheDocument());
    fireEvent.click(byId("admin-elevation-cancel"));

    await waitFor(() => expect(byId("admin-elevation-reverify")).toBeInTheDocument());

    await act(async () => {
        fireEvent.click(byId("admin-elevation-reverify"));
    });

    await waitFor(() => expect(byId("admin-elevation-end")).toBeInTheDocument());
    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
});

it("shows the remaining time without a live region and a single expiry notice", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.mocked(getAdminSessionElevation)
        .mockResolvedValueOnce(status(true, 125))
        .mockResolvedValueOnce(status(false))
        .mockResolvedValue(status(false));

    await renderGate();

    const remaining = () => byId("admin-elevation-remaining");

    expect(remaining()).toHaveTextContent("Time remaining 2:05");
    expect(remaining().closest("[aria-live], [role='status'], [role='alert']")).toBeNull();
    expect(byId("admin-elevation-lapsed")).toBeNull();

    await advance(5000);

    expect(remaining()).toHaveTextContent("Time remaining 2:00");

    await advance(120_000);

    await waitFor(() => expect(byId("admin-elevation-lapsed")).toBeInTheDocument());
    expect(byId("admin-elevation-lapsed")).toHaveAttribute("role", "status");
    expect(remaining()).toBeNull();
});

it("prompts once when the expired status still reports the elevation with no time left", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.mocked(getAdminSessionElevation)
        .mockResolvedValueOnce(status(true, 1))
        .mockResolvedValue({ ...status(true), expires: 0 });

    await renderGate();
    await advance(1000);

    await waitFor(() => expect(byId("admin-elevation-one-time-code")).toBeInTheDocument());

    await advance(5000);

    expect(getAdminSessionElevation).toHaveBeenCalledTimes(2);
    expect(getUserInfo).toHaveBeenCalledTimes(1);
    expect(generateAdminSessionElevation).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
    expect(byId("admin-elevation-lapsed")).toBeInTheDocument();
});

it("does not prompt for a status with no time left when the gate mounts", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.mocked(getAdminSessionElevation).mockResolvedValue({ ...status(true), expires: 0 });

    await renderGate();
    await advance(5000);

    expect(byId("admin-elevation-locked")).toBeInTheDocument();
    expect(getAdminSessionElevation).toHaveBeenCalledTimes(1);
    expect(getUserInfo).not.toHaveBeenCalled();
});

it("shows the lapsed notice when reauthentication is cancelled while the elevation is valid", async () => {
    vi.mocked(getAdminSessionElevation)
        .mockResolvedValueOnce(status(true))
        .mockResolvedValue({ ...status(true), require_reauthentication: true });

    await renderGate();

    expect(byId("admin-elevation-end")).toBeInTheDocument();

    const err = forbidden({ reauthentication: true });
    const request = vi.fn().mockRejectedValue(err);
    let promise: Promise<unknown> = Promise.resolve();

    await act(async () => {
        promise = withAdminElevation(request);
    });

    await waitFor(() => expect(byId("reauthenticate-password-textfield")).toBeInTheDocument());
    fireEvent.click(screen.getByText("Cancel"));

    await expect(promise).rejects.toBe(err);
    await waitFor(() => expect(byId("admin-elevation-lapsed")).toBeInTheDocument());
    expect(byId("admin-elevation-reverify")).toBeInTheDocument();
    expect(byId("admin-elevation-end")).not.toBeInTheDocument();
    expect(screen.queryByText("The administrator session is verified")).not.toBeInTheDocument();
    expect(screen.getByTestId("admin-content")).toBeInTheDocument();
    expect(request).toHaveBeenCalledTimes(1);
});

describe("user management under a lapsed elevation", () => {
    it("keeps entered values when the elevation is re-obtained during submit", async () => {
        vi.mocked(getAdminSessionElevation)
            .mockResolvedValueOnce(status(true))
            .mockResolvedValueOnce(status(false))
            .mockResolvedValue(status(true));
        vi.mocked(PostWithWarning).mockRejectedValueOnce(forbidden()).mockResolvedValueOnce({});

        await openNewUserDialog();

        await act(async () => {
            fireEvent.click(byId("new-user-submit"));
        });

        await waitFor(() => expect(byId("admin-elevation-one-time-code")).toBeInTheDocument());
        expectValuesKept();

        fireEvent.change(byId("admin-elevation-one-time-code"), { target: { value: "ABC123" } });
        fireEvent.click(byId("admin-elevation-verify"));

        await waitFor(
            () => expect(mocks.createSuccessNotification).toHaveBeenCalledWith("User created successfully."),
            {
                timeout: 3000,
            },
        );

        const calls = vi.mocked(PostWithWarning).mock.calls;

        expect(calls).toHaveLength(2);
        expect(calls[1]).toEqual(calls[0]);
        expect(calls[1][1]).toMatchObject({ password: "secret", username: "jane" });
        expect(byId("user-management-add")).toBeInTheDocument();
    });

    it("keeps entered values when the elevation is cancelled during submit", async () => {
        vi.mocked(getAdminSessionElevation).mockResolvedValueOnce(status(true)).mockResolvedValue(status(false));
        vi.mocked(PostWithWarning).mockRejectedValue(forbidden());

        await openNewUserDialog();

        await act(async () => {
            fireEvent.click(byId("new-user-submit"));
        });

        await waitFor(() => expect(byId("admin-elevation-cancel")).toBeInTheDocument());
        expectValuesKept();

        fireEvent.click(byId("admin-elevation-cancel"));

        await waitFor(() =>
            expect(mocks.createInfoNotification).toHaveBeenCalledWith(
                "The administrator session was not verified so no changes were made",
            ),
        );
        expect(mocks.createErrorNotification).not.toHaveBeenCalled();
        expect(PostWithWarning).toHaveBeenCalledTimes(1);
        expect(byId("admin-elevation-lapsed")).toBeInTheDocument();
        expectValuesKept();
    });

    it("keeps entered values when the elevation expires while the dialog is open", async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true });
        vi.mocked(getAdminSessionElevation).mockResolvedValueOnce(status(true, 2)).mockResolvedValue(status(false));

        await openNewUserDialog();
        await advance(2000);

        await waitFor(() => expect(byId("admin-elevation-cancel")).toBeInTheDocument());
        expectValuesKept();

        fireEvent.click(byId("admin-elevation-cancel"));

        await waitFor(() => expect(byId("admin-elevation-lapsed")).toBeInTheDocument());
        expectValuesKept();
        expect(PostWithWarning).not.toHaveBeenCalled();
    });
});
