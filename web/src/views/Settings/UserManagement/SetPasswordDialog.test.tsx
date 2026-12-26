// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { WarningResult } from "@services/Client";
import { postChangePasswordForUser, postChangePasswordForUserLogoutEverywhere } from "@services/UserManagement";
import SetUserPasswordDialog from "@views/Settings/UserManagement/SetPasswordDialog";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string, opts?: any) => (opts?.item ? `${key}:${opts.item}` : key) }),
}));

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();
const mockCreateInfo = vi.fn();
const mockCreateWarn = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createInfoNotification: mockCreateInfo,
        createSuccessNotification: mockCreateSuccess,
        createWarnNotification: mockCreateWarn,
    }),
}));

vi.mock("@services/UserManagement", () => ({
    postChangePasswordForUser: vi.fn(),
    postChangePasswordForUserLogoutEverywhere: vi.fn(),
}));

const onCancel = vi.fn();
const onSuccess = vi.fn();

const password = () => document.getElementById("set-password-password") as HTMLInputElement;
const confirm = () => document.getElementById("set-password-confirm") as HTMLInputElement;
const submit = () => document.getElementById("set-password-submit") as HTMLButtonElement;
const submitLogout = () => document.getElementById("set-password-submit-logout") as HTMLButtonElement;
const cancel = () => document.getElementById("set-password-cancel") as HTMLButtonElement;

beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(postChangePasswordForUser).mockReset();
    vi.mocked(postChangePasswordForUserLogoutEverywhere).mockReset();
    mockCreateWarn.mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    mockCreateInfo.mockReset();
    onCancel.mockReset();
    onSuccess.mockReset();
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("renders the title and the username in the message", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(screen.getByText("Set User Password")).toBeInTheDocument();
    expect(screen.getByText("Set a new password for user {{item}}.:john")).toBeInTheDocument();
    expect(password()).toHaveAttribute("type", "password");
    expect(confirm()).toHaveAttribute("type", "password");
});

it("keeps submit disabled until both passwords are non-empty and match", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(submit()).toBeDisabled();

    fireEvent.change(password(), { target: { value: "secret1" } });
    expect(submit()).toBeDisabled();

    fireEvent.change(confirm(), { target: { value: "secret2" } });
    expect(submit()).toBeDisabled();

    fireEvent.change(confirm(), { target: { value: "secret1" } });
    expect(submit()).toBeEnabled();
    expect(submitLogout()).toBeEnabled();
});

it("keeps sign out everywhere disabled until the passwords match", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(submitLogout()).toBeDisabled();

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret2" } });
    expect(submitLogout()).toBeDisabled();
});

it("only shows the mismatch message once the confirmation is non-empty", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    expect(screen.queryByText("Passwords do not match")).not.toBeInTheDocument();

    fireEvent.change(confirm(), { target: { value: "x" } });
    expect(screen.getByText("Passwords do not match")).toBeInTheDocument();

    fireEvent.change(confirm(), { target: { value: "secret1" } });
    expect(screen.queryByText("Passwords do not match")).not.toBeInTheDocument();
});

it("submits the password, notifies and closes on success", async () => {
    vi.mocked(postChangePasswordForUser).mockResolvedValue({});

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(postChangePasswordForUser).toHaveBeenCalledWith("john", "secret1");
    expect(mockCreateSuccess).toHaveBeenCalledWith("Password updated successfully.");
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("only sets the password with the plain submit", async () => {
    vi.mocked(postChangePasswordForUser).mockResolvedValue({});

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(postChangePasswordForUserLogoutEverywhere).not.toHaveBeenCalled();
});

it("sets the password and signs the user out everywhere", async () => {
    vi.mocked(postChangePasswordForUserLogoutEverywhere).mockResolvedValue({});

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submitLogout());
    });

    expect(postChangePasswordForUserLogoutEverywhere).toHaveBeenCalledWith("john", "secret1");
    expect(postChangePasswordForUser).not.toHaveBeenCalled();
    expect(mockCreateSuccess).toHaveBeenCalledWith("Password updated successfully.");
    expect(mockCreateWarn).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("warns when the user could not be signed out everywhere", async () => {
    vi.mocked(postChangePasswordForUserLogoutEverywhere).mockResolvedValue({
        warning: "user_password_change_logout_incomplete",
    });

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submitLogout());
    });

    expect(mockCreateWarn).toHaveBeenCalledWith(
        "The password has been changed but some of the user's sessions could not be signed out",
    );
    expect(mockCreateSuccess).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("warns when the user could not be signed out after only setting the password", async () => {
    vi.mocked(postChangePasswordForUser).mockResolvedValue({
        warning: "user_password_change_logout_incomplete",
    });

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(mockCreateWarn).toHaveBeenCalledWith(
        "The password has been changed but some of the user's sessions could not be signed out",
    );
    expect(mockCreateSuccess).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("notifies an error and keeps the dialog open with its values on failure", async () => {
    vi.mocked(postChangePasswordForUser).mockRejectedValue(new Error("boom"));

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(mockCreateError).toHaveBeenCalledWith("Error updating password.");
    expect(onCancel).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(password().value).toBe("secret1");
    expect(confirm().value).toBe("secret1");
    expect(submit()).toBeEnabled();
});

it("disables the inputs and buttons while the request is in flight", async () => {
    let resolve: () => void = () => {};
    vi.mocked(postChangePasswordForUser).mockReturnValue(
        new Promise<WarningResult>((r) => {
            resolve = () => r({});
        }),
    );

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(password()).toBeDisabled();
    expect(confirm()).toBeDisabled();
    expect(submit()).toBeDisabled();
    expect(cancel()).toBeDisabled();

    await act(async () => {
        resolve();
    });

    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("clears the fields and closes when cancel is clicked", () => {
    const { rerender } = render(
        <SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />,
    );

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.click(cancel());

    expect(onCancel).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(postChangePasswordForUser).not.toHaveBeenCalled();

    rerender(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);
    expect(password().value).toBe("");
});

const failureCodeCases = [
    {
        code: "user_self_password_change_forbidden",
        expected:
            "An administrator cannot change their own password here, use the password change in the user settings",
        name: "shows the translated message for user_self_password_change_forbidden",
        status: 403,
    },
    {
        code: "password_policy",
        expected: "Your supplied password does not meet the password policy requirements",
        name: "shows the translated message for password_policy",
        status: 400,
    },
];

describe("password change failures", () => {
    for (const tc of failureCodeCases) {
        it(tc.name, async () => {
            vi.mocked(postChangePasswordForUser).mockRejectedValue(
                new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                    data: { code: tc.code, message: "raw", status: "KO" },
                    status: tc.status,
                } as AxiosResponse),
            );

            render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

            fireEvent.change(password(), { target: { value: "secret1" } });
            fireEvent.change(confirm(), { target: { value: "secret1" } });

            await act(async () => {
                fireEvent.click(submit());
            });

            expect(mockCreateError).toHaveBeenCalledWith(tc.expected);
            expect(onCancel).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();
        });
    }
});

it("does not submit when there is no username even with matching passwords", () => {
    render(<SetUserPasswordDialog open={true} username="" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });
    fireEvent.click(submit());

    expect(postChangePasswordForUser).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
});

it("ignores Escape while the request is in flight", async () => {
    let resolve: () => void = () => {};
    vi.mocked(postChangePasswordForUser).mockReturnValue(
        new Promise<WarningResult>((r) => {
            resolve = () => r({});
        }),
    );

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(onCancel).not.toHaveBeenCalled();

    await act(async () => {
        resolve();
    });
});

it("closes and clears the fields when Escape is pressed while idle", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(onCancel).toHaveBeenCalledOnce();
    expect(postChangePasswordForUser).not.toHaveBeenCalled();
});

it("sets autocomplete to new-password on both inputs", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    expect(password()).toHaveAttribute("autocomplete", "new-password");
    expect(confirm()).toHaveAttribute("autocomplete", "new-password");
});

it("submits on Enter", async () => {
    vi.mocked(postChangePasswordForUser).mockResolvedValue({});

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    expect(submit()).toHaveAttribute("type", "submit");

    await act(async () => {
        fireEvent.submit(confirm().closest("form")!);
    });

    expect(postChangePasswordForUser).toHaveBeenCalledWith("john", "secret1");
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("does not submit the form when the passwords do not match", async () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret2" } });

    await act(async () => {
        fireEvent.submit(confirm().closest("form")!);
    });

    expect(postChangePasswordForUser).not.toHaveBeenCalled();
});

it("notifies that no changes were made when the administrator elevation is cancelled", async () => {
    vi.mocked(postChangePasswordForUser).mockRejectedValue(
        new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
            data: { data: { admin_elevation: true }, status: "KO" },
            status: 403,
        } as AxiosResponse),
    );

    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "secret1" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(mockCreateInfo).toHaveBeenCalledWith("The administrator session was not verified so no changes were made");
    expect(mockCreateError).not.toHaveBeenCalled();
    expect(onCancel).not.toHaveBeenCalled();
});

it("shows an error and blocks submission when the password is longer than the maximum bytes", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    const value = "é".repeat(129);

    fireEvent.change(password(), { target: { value } });
    fireEvent.change(confirm(), { target: { value } });

    expect(screen.getAllByText("The password must not be longer than {{max}} bytes")).toHaveLength(2);
    expect(password()).toHaveAttribute("aria-invalid", "true");
    expect(submit()).toBeDisabled();

    fireEvent.submit(password().closest("form") as HTMLFormElement);

    expect(postChangePasswordForUser).not.toHaveBeenCalled();
});

it("shows an error when only the confirmation is longer than the maximum bytes", () => {
    render(<SetUserPasswordDialog open={true} username="john" onCancel={onCancel} onSuccess={onSuccess} />);

    fireEvent.change(password(), { target: { value: "secret1" } });
    fireEvent.change(confirm(), { target: { value: "a".repeat(257) } });

    expect(screen.getByText("The password must not be longer than {{max}} bytes")).toBeInTheDocument();
    expect(screen.queryByText("Passwords do not match")).not.toBeInTheDocument();
    expect(submit()).toBeDisabled();
});
