// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { downloadCsv } from "@components/DataTable/csv";
import { useAutheliaState } from "@hooks/State";
import { useAllUserInfoGET } from "@hooks/UserManagement";
import {
    deleteUser,
    postChangePasswordForUser,
    postNewUser,
    postSendResetPasswordEmailForUser,
} from "@services/UserManagement";
import UserManagementView from "@views/Settings/UserManagement/UserManagementView";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: any) => (opts ? `${key}:${Object.values(opts).join(",")}` : key),
    }),
}));

vi.mock("@components/DataTable/csv", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@components/DataTable/csv")>();

    return { ...actual, downloadCsv: vi.fn() };
});

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();
const mockCreateWarn = vi.fn();
const mockCreateInfo = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createInfoNotification: mockCreateInfo,
        createSuccessNotification: mockCreateSuccess,
        createWarnNotification: mockCreateWarn,
    }),
}));

const mocks = vi.hoisted(() => ({
    error: null as Error | null,
    metadata: undefined as any,
    realDeleteUserDialog: false,
    realNewUserDialog: false,
    realSetPasswordDialog: false,
    refetchUsers: vi.fn(),
    state: undefined as any,
    stateError: null as Error | null,
    users: undefined as any[] | undefined,
}));

vi.mock("@hooks/UserManagement", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useAllUserInfoGET: vi.fn(() => mockQueryResult(mocks.users, { error: mocks.error })),
        useRefreshAllUserInfo: () => mocks.refetchUsers,
        useUserManagementAttributeMetadataGET: () => mockQueryResult(mocks.metadata),
    };
});

vi.mock("@hooks/GroupManagement", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return { useAllGroupsGET: () => mockQueryResult(undefined) };
});

vi.mock("@hooks/State", async () => {
    const { mockQueryResult } = await import("@utils/Testing");

    return { useAutheliaState: vi.fn(() => mockQueryResult(mocks.state, { error: mocks.stateError })) };
});

vi.mock("@services/UserManagement", () => ({
    deleteUser: vi.fn(),
    postChangePasswordForUser: vi.fn(),
    postNewUser: vi.fn(),
    postSendResetPasswordEmailForUser: vi.fn(),
}));

vi.mock("@views/Settings/UserManagement/EditUserDialog", () => ({
    default: (props: any) => (
        <div
            data-testid="edit-user-dialog"
            data-open={String(props.open)}
            data-username={props.user?.username ?? ""}
            data-display-name={props.user?.display_name ?? ""}
        >
            <button data-testid="edit-user-close" onClick={() => props.onClose()} />
            <button
                data-testid="edit-user-success"
                onClick={() => {
                    props.onSuccess();
                    props.onClose();
                }}
            />
        </div>
    ),
}));

vi.mock("@views/Settings/UserManagement/NewUserDialog", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@views/Settings/UserManagement/NewUserDialog")>();

    return {
        default: (props: any) =>
            mocks.realNewUserDialog ? (
                <actual.default {...props} />
            ) : (
                <div data-testid="new-user-dialog" data-open={String(props.open)}>
                    <button data-testid="new-user-close" onClick={() => props.onClose()} />
                    <button
                        data-testid="new-user-success"
                        onClick={() => {
                            props.onSuccess();
                            props.onClose();
                        }}
                    />
                </div>
            ),
    };
});

vi.mock("@views/Settings/UserManagement/VerifyDeleteUserDialog", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@views/Settings/UserManagement/VerifyDeleteUserDialog")>();

    return {
        default: (props: any) =>
            mocks.realDeleteUserDialog ? (
                <actual.default {...props} />
            ) : (
                <div
                    data-testid="verify-delete-user-dialog"
                    data-open={String(props.open)}
                    data-username={props.username}
                >
                    <button data-testid="verify-delete-user-close" onClick={() => props.onCancel()} />
                    <button
                        data-testid="verify-delete-user-success"
                        onClick={() => {
                            props.onSuccess();
                            props.onCancel();
                        }}
                    />
                </div>
            ),
    };
});

vi.mock("@views/Settings/UserManagement/SetPasswordDialog", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@views/Settings/UserManagement/SetPasswordDialog")>();

    return {
        default: (props: any) =>
            mocks.realSetPasswordDialog ? (
                <actual.default {...props} />
            ) : (
                <div data-testid="set-password-dialog" data-open={String(props.open)} data-username={props.username}>
                    <button data-testid="set-password-close" onClick={() => props.onCancel()} />
                    <button
                        data-testid="set-password-success"
                        onClick={() => {
                            props.onSuccess();
                            props.onCancel();
                        }}
                    />
                </div>
            ),
    };
});

vi.mock("@views/Settings/Common/VerifyActionDialog", () => ({
    default: (props: any) => (
        <div
            data-testid="verify-action-dialog"
            data-open={String(props.open)}
            data-title={props.title}
            data-message={props.message}
            data-confirm={props.confirmText}
            data-pending={String(Boolean(props.pending))}
        >
            <button data-testid="verify-action-confirm" onClick={() => props.onConfirm()} />
            <button data-testid="verify-action-cancel" onClick={() => props.onCancel()} />
        </div>
    ),
}));

const users = [
    {
        display_name: "John Doe",
        has_duo: false,
        has_totp: true,
        has_webauthn: false,
        last_logged_in: "2024-01-02T03:04:05Z",
        mail: ["john@example.com"],
        method: "totp",
        user_created_at: "2023-12-01T00:00:00Z",
        username: "john",
    },
    {
        display_name: "Alice",
        has_duo: false,
        has_totp: false,
        has_webauthn: false,
        mail: [],
        method: "webauthn",
        username: "alice",
    },
];

const byId = (id: string) => document.getElementById(id) as HTMLElement;
const dialog = (testId: string) => screen.getByTestId(testId);
const rowOf = (username: string) => screen.getByText(username).closest('[role="row"]') as HTMLElement;

const renderView = async () => {
    await act(async () => {
        render(<UserManagementView />);
    });
};

beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(deleteUser).mockReset();
    vi.mocked(postChangePasswordForUser).mockReset();
    vi.mocked(postNewUser).mockReset();
    vi.mocked(postSendResetPasswordEmailForUser).mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    mockCreateWarn.mockReset();
    mockCreateInfo.mockReset();
    mocks.error = null;
    mocks.refetchUsers.mockReset();
    mocks.metadata = undefined;
    mocks.realDeleteUserDialog = false;
    mocks.realNewUserDialog = false;
    mocks.realSetPasswordDialog = false;
    mocks.state = undefined;
    mocks.stateError = null;
    mocks.users = users;
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("requests the users and the state and renders the heading", async () => {
    await renderView();

    expect(useAllUserInfoGET).toHaveBeenCalled();
    expect(useAutheliaState).toHaveBeenCalled();
    expect(mocks.refetchUsers).not.toHaveBeenCalled();
    expect(screen.getByText("User Management")).toBeInTheDocument();
    expect(byId("user-management-add")).toHaveTextContent("Add a {{item}}:user");
});

it("notifies when the users cannot be fetched", async () => {
    mocks.users = undefined;
    mocks.error = new Error("boom");

    await renderView();

    expect(mockCreateError).toHaveBeenCalledWith("There was an issue retrieving user info");
});

it("renders one row per user with the formatted columns", async () => {
    await renderView();

    const john = rowOf("john");
    expect(within(john).getByText("John Doe")).toBeInTheDocument();
    expect(within(john).getByText("john@example.com")).toBeInTheDocument();
    expect(within(john).getByText("TOTP")).toBeInTheDocument();
    expect(
        within(john).getByText(`{{when, datetime}}:[object Object],${new Date("2024-01-02T03:04:05Z")}`),
    ).toBeInTheDocument();
    expect(
        within(john).getByText(`{{when, datetime}}:[object Object],${new Date("2023-12-01T00:00:00Z")}`),
    ).toBeInTheDocument();

    const alice = rowOf("alice");
    expect(within(alice).getByText("Alice")).toBeInTheDocument();
    expect(within(alice).queryByText("TOTP")).not.toBeInTheDocument();
    expect(within(alice).queryByText("WebAuthn")).not.toBeInTheDocument();
    expect(within(alice).getAllByText("-").length).toBeGreaterThanOrEqual(4);
});

it("exports users as CSV", async () => {
    mocks.users = [
        { ...users[0], last_password_change: "2023-12-02T00:00:00Z" },
        users[1],
        { has_duo: true, has_totp: false, has_webauthn: false, method: "webauthn", username: "carol" },
        { display_name: "=HYPERLINK(1)", mail: ["a@x.com", "b@x.com"], username: "-5" },
    ];

    await renderView();

    fireEvent.click(byId("user-management-table-export"));

    expect(downloadCsv).toHaveBeenCalledExactlyOnceWith(
        "users.csv",
        [
            "'Username,'Display Name,'Email,'Last Log In,'Last Password Change,'User Created At,'Default 2FA Method",
            "'-5,'=HYPERLINK(1),'a@x.com; b@x.com,,,,",
            "'alice,'Alice,,,,,",
            "'carol,,,,,,'WebAuthn",
            "'john,'John Doe,'john@example.com,'2024-01-02T03:04:05.000Z,'2023-12-02T00:00:00.000Z,'2023-12-01T00:00:00.000Z,'TOTP",
        ].join("\r\n"),
    );
});

it("sorts the rows by username ascending", async () => {
    await renderView();

    const alice = screen.getByText("alice");
    const john = screen.getByText("john");

    expect(alice.compareDocumentPosition(john) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("renders no rows while the users are not loaded", async () => {
    mocks.users = undefined;

    await renderView();

    expect(screen.queryByText("john")).not.toBeInTheDocument();
    expect(mockCreateError).not.toHaveBeenCalled();
});

it("opens and closes the new user dialog", async () => {
    await renderView();

    expect(dialog("new-user-dialog")).toHaveAttribute("data-open", "false");

    fireEvent.click(byId("user-management-add"));
    expect(dialog("new-user-dialog")).toHaveAttribute("data-open", "true");

    fireEvent.click(screen.getByTestId("new-user-close"));
    expect(dialog("new-user-dialog")).toHaveAttribute("data-open", "false");
});

it("opens the edit dialog for the row's user from the edit action", async () => {
    await renderView();

    fireEvent.click(byId("user-row-john-edit"));

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-username", "john");

    fireEvent.click(screen.getByTestId("edit-user-close"));

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-open", "false");
});

it("passes the refetched user to the edit dialog", async () => {
    let view: ReturnType<typeof render> | undefined;

    await act(async () => {
        view = render(<UserManagementView />);
    });

    fireEvent.click(byId("user-row-john-edit"));

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-display-name", "John Doe");

    fireEvent.click(screen.getByTestId("edit-user-success"));

    mocks.users = [{ ...users[0], display_name: "Johnny" }, users[1]];

    await act(async () => {
        view!.rerender(<UserManagementView />);
    });

    fireEvent.click(byId("user-row-john-edit"));

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-username", "john");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-display-name", "Johnny");
});

it("does not open the edit dialog for a user removed while the menu is open", async () => {
    let view: ReturnType<typeof render> | undefined;

    await act(async () => {
        view = render(<UserManagementView />);
    });

    fireEvent.click(byId("user-row-alice-more"));

    mocks.users = [users[0]];

    await act(async () => {
        view!.rerender(<UserManagementView />);
    });

    fireEvent.click(screen.getByText("Edit User"));

    expect(mockCreateInfo).toHaveBeenCalledWith("The user no longer exists");
    expect(screen.queryByTestId("edit-user-dialog")).not.toBeInTheDocument();
});

it("keeps the last known user while the edit dialog is open after the user is removed", async () => {
    let view: ReturnType<typeof render> | undefined;

    await act(async () => {
        view = render(<UserManagementView />);
    });

    fireEvent.click(byId("user-row-john-edit"));

    mocks.users = [users[1]];

    await act(async () => {
        view!.rerender(<UserManagementView />);
    });

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-username", "john");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-display-name", "John Doe");
    expect(mockCreateInfo).not.toHaveBeenCalled();
});

it("opens the edit dialog when a row is double clicked", async () => {
    await renderView();

    fireEvent.doubleClick(rowOf("alice"));

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-username", "alice");
});

it("opens the delete confirmation for the row's user from the delete action", async () => {
    await renderView();

    fireEvent.click(byId("user-row-alice-delete"));

    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-username", "alice");

    fireEvent.click(screen.getByTestId("verify-delete-user-close"));

    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-open", "false");
});

it("offers the extra actions in the row menu", async () => {
    await renderView();

    fireEvent.click(byId("user-row-john-more"));

    expect(screen.getByText("Send Password Reset Email")).toBeInTheDocument();
    expect(screen.getByText("Change Password")).toBeInTheDocument();
    expect(screen.getByText("Edit User")).toBeInTheDocument();
    expect(screen.getByText("Delete User")).toBeInTheDocument();
});

it("sends a password reset email after confirmation without refetching", async () => {
    vi.mocked(postSendResetPasswordEmailForUser).mockResolvedValue(undefined);

    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Send Password Reset Email"));

    expect(dialog("verify-action-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("verify-action-dialog").getAttribute("data-message")).toContain("john");
    expect(postSendResetPasswordEmailForUser).not.toHaveBeenCalled();

    await act(async () => {
        fireEvent.click(screen.getByTestId("verify-action-confirm"));
    });

    expect(postSendResetPasswordEmailForUser).toHaveBeenCalledWith("john");
    expect(mockCreateSuccess).toHaveBeenCalledWith("Password reset email sent successfully");
    await waitFor(() => expect(dialog("verify-action-dialog")).toHaveAttribute("data-open", "false"));
    expect(mocks.refetchUsers).not.toHaveBeenCalled();
});

it("keeps the confirmation open and notifies when the reset email fails", async () => {
    vi.mocked(postSendResetPasswordEmailForUser).mockRejectedValue(new Error("boom"));

    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Send Password Reset Email"));

    await act(async () => {
        fireEvent.click(screen.getByTestId("verify-action-confirm"));
    });

    expect(mockCreateError).toHaveBeenCalledWith("Error sending password reset email");
    expect(dialog("verify-action-dialog")).toHaveAttribute("data-open", "true");
});

it("ignores a second reset email confirmation while pending", async () => {
    let finish: () => void = () => undefined;
    vi.mocked(postSendResetPasswordEmailForUser).mockImplementation(
        () => new Promise<any>((resolve) => (finish = () => resolve(undefined))),
    );

    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Send Password Reset Email"));

    expect(dialog("verify-action-dialog")).toHaveAttribute("data-pending", "false");

    await act(async () => {
        fireEvent.click(screen.getByTestId("verify-action-confirm"));
    });

    expect(dialog("verify-action-dialog")).toHaveAttribute("data-pending", "true");

    await act(async () => {
        fireEvent.click(screen.getByTestId("verify-action-confirm"));
    });

    expect(postSendResetPasswordEmailForUser).toHaveBeenCalledOnce();

    await act(async () => {
        finish();
    });

    expect(dialog("verify-action-dialog")).toHaveAttribute("data-pending", "false");
    expect(dialog("verify-action-dialog")).toHaveAttribute("data-open", "false");
    expect(mockCreateSuccess).toHaveBeenCalledOnce();
});

it("cancels the password reset confirmation", async () => {
    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Send Password Reset Email"));
    fireEvent.click(screen.getByTestId("verify-action-cancel"));

    expect(dialog("verify-action-dialog")).toHaveAttribute("data-open", "false");
    expect(postSendResetPasswordEmailForUser).not.toHaveBeenCalled();
});

it("opens the set password dialog from the row menu", async () => {
    await renderView();

    fireEvent.click(byId("user-row-alice-more"));
    fireEvent.click(screen.getByText("Change Password"));

    expect(dialog("set-password-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("set-password-dialog")).toHaveAttribute("data-username", "alice");

    fireEvent.click(screen.getByTestId("set-password-close"));

    expect(dialog("set-password-dialog")).toHaveAttribute("data-open", "false");
});

it("opens the edit dialog from the row menu", async () => {
    await renderView();

    fireEvent.click(byId("user-row-alice-more"));
    fireEvent.click(screen.getByText("Edit User"));

    expect(dialog("edit-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("edit-user-dialog")).toHaveAttribute("data-username", "alice");
});

it("opens the delete confirmation from the row menu", async () => {
    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Delete User"));

    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-username", "john");
});

const forbidden = (code: string) =>
    new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data: { code, message: "raw", status: "KO" },
        status: 403,
    } as AxiosResponse);

const signedInAs = (username: string) => ({
    authentication_level: 2,
    factor_knowledge: true,
    username,
});

it("hides the reset email action on the administrator's own row", async () => {
    mocks.state = signedInAs("john");

    await renderView();

    fireEvent.click(byId("user-row-john-more"));

    expect(byId("user-menu-reset-email")).toBeNull();
    expect(screen.queryByText("Send Password Reset Email")).toBeNull();
});

it("hides the password change action on the administrator's own row", async () => {
    mocks.state = signedInAs("john");

    await renderView();

    fireEvent.click(byId("user-row-john-more"));

    expect(byId("user-menu-change-password")).toBeNull();
    expect(screen.queryByText("Change Password")).toBeNull();
});

it("matches the own row without regard to case", async () => {
    mocks.state = signedInAs("JoHn");

    await renderView();

    fireEvent.click(byId("user-row-john-more"));

    expect(byId("user-menu-reset-email")).toBeNull();
    expect(byId("user-menu-change-password")).toBeNull();
});

it("keeps edit and delete on the own row", async () => {
    mocks.state = signedInAs("john");

    await renderView();

    expect(byId("user-row-john-edit")).toBeInTheDocument();
    expect(byId("user-row-john-delete")).toBeInTheDocument();

    fireEvent.click(byId("user-row-john-more"));

    expect(byId("user-menu-edit")).toBeInTheDocument();
    expect(byId("user-menu-delete")).toBeInTheDocument();

    fireEvent.click(screen.getByText("Delete User"));

    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-open", "true");
    expect(dialog("verify-delete-user-dialog")).toHaveAttribute("data-username", "john");
});

it("shows both password actions on another administrator's row", async () => {
    mocks.state = signedInAs("john");

    await renderView();

    fireEvent.click(byId("user-row-alice-more"));

    expect(byId("user-menu-reset-email")).toBeInTheDocument();
    expect(byId("user-menu-change-password")).toBeInTheDocument();
});

it("shows both password actions while the state is not loaded", async () => {
    await renderView();

    fireEvent.click(byId("user-row-john-more"));

    expect(byId("user-menu-reset-email")).toBeInTheDocument();
    expect(byId("user-menu-change-password")).toBeInTheDocument();
});

it("shows both password actions when the state fails to load", async () => {
    mocks.stateError = new Error("boom");

    await renderView();

    fireEvent.click(byId("user-row-john-more"));

    expect(byId("user-menu-reset-email")).toBeInTheDocument();
    expect(byId("user-menu-change-password")).toBeInTheDocument();
});

it("shows the translated message when a reset is refused for the administrator's own account", async () => {
    mocks.stateError = new Error("boom");
    vi.mocked(postSendResetPasswordEmailForUser).mockRejectedValue(forbidden("user_self_reset_forbidden"));

    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Send Password Reset Email"));

    await act(async () => {
        fireEvent.click(screen.getByTestId("verify-action-confirm"));
    });

    expect(mockCreateError).toHaveBeenCalledWith(
        "An administrator cannot send themselves a password reset, use the password change in the user settings:portal",
    );
    expect(dialog("verify-action-dialog")).toHaveAttribute("data-open", "true");
});

it("shows the translated message when a reset is refused because the user has no email", async () => {
    vi.mocked(postSendResetPasswordEmailForUser).mockRejectedValue(
        new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
            data: { code: "user_no_email", message: "raw", status: "KO" },
            status: 400,
        } as AxiosResponse),
    );

    await renderView();

    fireEvent.click(byId("user-row-alice-more"));
    fireEvent.click(screen.getByText("Send Password Reset Email"));

    await act(async () => {
        fireEvent.click(screen.getByTestId("verify-action-confirm"));
    });

    expect(mockCreateError).toHaveBeenCalledWith(
        "The user has no email address, change their password directly instead:portal",
    );
});

it("shows the translated message when a password change is refused for the administrator's own account", async () => {
    mocks.stateError = new Error("boom");
    mocks.realSetPasswordDialog = true;
    vi.mocked(postChangePasswordForUser).mockRejectedValue(forbidden("user_self_password_change_forbidden"));

    await renderView();

    fireEvent.click(byId("user-row-john-more"));
    fireEvent.click(screen.getByText("Change Password"));

    fireEvent.change(byId("set-password-password"), { target: { value: "secret1" } });
    fireEvent.change(byId("set-password-confirm"), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(byId("set-password-submit"));
    });

    expect(postChangePasswordForUser).toHaveBeenCalledWith("john", "secret1");
    expect(mockCreateError).toHaveBeenCalledWith(
        "An administrator cannot change their own password here, use the password change in the user settings:portal",
    );
});

const dialogCases = [
    {
        cancel: "edit-user-close",
        dialog: "edit-user-dialog",
        name: "edit user",
        open: () => fireEvent.click(byId("user-row-john-edit")),
        success: "edit-user-success",
    },
    {
        cancel: "new-user-close",
        dialog: "new-user-dialog",
        name: "new user",
        open: () => fireEvent.click(byId("user-management-add")),
        success: "new-user-success",
    },
    {
        cancel: "verify-delete-user-close",
        dialog: "verify-delete-user-dialog",
        name: "delete user",
        open: () => fireEvent.click(byId("user-row-alice-delete")),
        success: "verify-delete-user-success",
    },
    {
        cancel: "set-password-close",
        dialog: "set-password-dialog",
        name: "set password",
        open: () => {
            fireEvent.click(byId("user-row-alice-more"));
            fireEvent.click(screen.getByText("Change Password"));
        },
        success: "set-password-success",
    },
];

describe("does not refetch when a dialog is cancelled", () => {
    for (const tc of [
        ...dialogCases,
        {
            cancel: "verify-action-cancel",
            dialog: "verify-action-dialog",
            name: "password reset email",
            open: () => {
                fireEvent.click(byId("user-row-alice-more"));
                fireEvent.click(screen.getByText("Send Password Reset Email"));
            },
            success: "",
        },
    ]) {
        it(tc.name, async () => {
            await renderView();

            tc.open();
            expect(dialog(tc.dialog)).toHaveAttribute("data-open", "true");

            fireEvent.click(screen.getByTestId(tc.cancel));

            expect(dialog(tc.dialog)).toHaveAttribute("data-open", "false");
            expect(mocks.refetchUsers).not.toHaveBeenCalled();
        });
    }
});

describe("refetches after success", () => {
    for (const tc of dialogCases) {
        it(tc.name, async () => {
            await renderView();

            tc.open();
            fireEvent.click(screen.getByTestId(tc.success));

            expect(dialog(tc.dialog)).toHaveAttribute("data-open", "false");
            expect(mocks.refetchUsers).toHaveBeenCalledOnce();
        });
    }
});

it("refetches after a user is created with a warning", async () => {
    mocks.realNewUserDialog = true;
    mocks.metadata = {
        required_attributes: ["username", "password"],
        supported_attributes: { password: { type: "password" }, username: { type: "text" } },
        username_rule: { max_length: 100, min_length: 1, pattern: "^[a-z]+$" },
    };
    vi.mocked(postNewUser).mockResolvedValue({ warning: "user_create_incomplete" });

    await renderView();

    fireEvent.click(byId("user-management-add"));
    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

    await act(async () => {
        fireEvent.click(byId("new-user-submit"));
    });

    await waitFor(() => expect(mocks.refetchUsers).toHaveBeenCalledOnce());
    expect(mockCreateWarn).toHaveBeenCalledWith("The user has been created but metadata creation failed:portal");
    expect(mockCreateError).not.toHaveBeenCalled();
});

it("refetches after a user is deleted with a warning", async () => {
    mocks.realDeleteUserDialog = true;
    vi.mocked(deleteUser).mockResolvedValue({ warning: "user_delete_incomplete" });

    await renderView();

    fireEvent.click(byId("user-row-alice-delete"));
    fireEvent.change(byId("verify-delete-user-input"), { target: { value: "alice" } });

    await act(async () => {
        fireEvent.click(byId("verify-delete-user-confirm"));
    });

    expect(deleteUser).toHaveBeenCalledWith("alice");
    expect(mocks.refetchUsers).toHaveBeenCalledOnce();
    expect(mockCreateWarn).toHaveBeenCalledWith(
        "The user has been deleted but some of their data could not be removed:portal",
    );
    expect(mockCreateError).not.toHaveBeenCalled();
});

it("does not refetch when deleting a user fails", async () => {
    mocks.realDeleteUserDialog = true;
    vi.mocked(deleteUser).mockRejectedValue(new Error("boom"));

    await renderView();

    fireEvent.click(byId("user-row-alice-delete"));
    fireEvent.change(byId("verify-delete-user-input"), { target: { value: "alice" } });

    await act(async () => {
        fireEvent.click(byId("verify-delete-user-confirm"));
    });

    expect(mockCreateError).toHaveBeenCalledWith("Error deleting user.");
    expect(mocks.refetchUsers).not.toHaveBeenCalled();
});

it("sorts by each date column using the raw timestamps", async () => {
    mocks.users = [
        { has_duo: false, has_totp: false, has_webauthn: false, username: "carol" },
        {
            ...users[0],
            last_logged_in: "2024-03-01T00:00:00Z",
            last_password_change: "2023-12-02T00:00:00Z",
            user_created_at: "2023-01-01T00:00:00Z",
        },
        {
            ...users[1],
            last_logged_in: "2024-01-01T00:00:00Z",
            last_password_change: "2023-12-01T00:00:00Z",
            user_created_at: "2023-02-01T00:00:00Z",
        },
    ];

    await renderView();

    const usernames = () =>
        within(document.getElementById("user-management-table")!)
            .getAllByRole("row")
            .filter((row) => row.querySelector("td"))
            .map((row) => row.textContent!.replace(/^(alice|carol|john).*$/, "$1"));

    fireEvent.click(screen.getByText("Last Log In"));

    expect(usernames()).toEqual(["john", "alice", "carol"]);

    fireEvent.click(screen.getByText("Last Log In"));

    expect(usernames()).toEqual(["carol", "alice", "john"]);

    fireEvent.click(screen.getByText("Last Password Change"));

    expect(usernames()).toEqual(["john", "alice", "carol"]);

    fireEvent.click(screen.getByText("User Created At"));

    expect(usernames()).toEqual(["alice", "john", "carol"]);
});

it("shows the hidden authentication method columns once they are enabled", async () => {
    mocks.users = [...users, { has_duo: true, has_totp: false, has_webauthn: true, username: "erin" }];

    await renderView();

    fireEvent.click(within(screen.getByText("Username").closest("th")!).getByLabelText("Column options"));
    fireEvent.click(await screen.findByText("Manage Columns"));

    for (const label of ["WebAuthn?", "Totp?", "Duo?"]) {
        fireEvent.click(await screen.findByRole("checkbox", { name: label }));
    }

    const john = rowOf("john");

    expect(within(john).getAllByText("Yes")).toHaveLength(1);
    expect(within(john).getAllByText("No")).toHaveLength(2);
    expect(within(rowOf("alice")).getAllByText("No")).toHaveLength(3);
    expect(within(rowOf("erin")).getAllByText("Yes")).toHaveLength(2);
});

it("does not open the row menu when the row's menu button cannot be found", async () => {
    await renderView();

    const button = byId("user-row-john-more");
    const original = document.getElementById.bind(document);

    vi.spyOn(document, "getElementById").mockImplementation((id) =>
        id === "user-row-john-more" ? null : original(id),
    );

    fireEvent.click(button);

    expect(screen.queryByText("Edit User")).not.toBeInTheDocument();
});
