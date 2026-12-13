// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import {
    deleteAdminSessionElevation,
    generateAdminSessionElevation,
    verifyAdminSessionElevation,
} from "@services/AdminSessionElevation";
import { RateLimitedError } from "@services/RateLimit";
import { deleteUserSessionElevation } from "@services/UserSessionElevation";
import AdminElevationDialog, { AdminElevationDialogResult } from "@views/Settings/Common/AdminElevationDialog";

const mocks = vi.hoisted(() => ({
    createErrorNotification: vi.fn(),
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, options?: { count?: number }) =>
            options?.count === undefined ? key : `${key}:${options.count}`,
    }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mocks.createErrorNotification,
    }),
}));

vi.mock("@components/OneTimeCodeTextField", () => ({
    default: (props: any) => (
        <input
            data-testid="one-time-code"
            id={props.id}
            ref={props.inputRef}
            value={props.value}
            aria-invalid={props.error}
            disabled={props.disabled}
            onChange={props.onChange}
            onKeyDown={props.onKeyDown}
        />
    ),
}));

vi.mock("@components/SuccessIcon", () => ({
    default: () => <div data-testid="success-icon" />,
}));

vi.mock("@services/AdminSessionElevation", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@services/AdminSessionElevation")>()),
    deleteAdminSessionElevation: vi.fn(),
    generateAdminSessionElevation: vi.fn(),
    verifyAdminSessionElevation: vi.fn(),
}));

vi.mock("@services/UserSessionElevation", () => ({
    deleteUserSessionElevation: vi.fn(),
}));

const generateMock = vi.mocked(generateAdminSessionElevation);
const verifyMock = vi.mocked(verifyAdminSessionElevation);
const deleteMock = vi.mocked(deleteUserSessionElevation);

function forbidden(data: unknown) {
    return new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data: { data, status: "KO" },
        status: 403,
    } as AxiosResponse);
}

function renderDialog(opening = true) {
    const handleClosed = vi.fn<(_result: AdminElevationDialogResult) => void>();
    const result = render(<AdminElevationDialog opening={opening} handleClosed={handleClosed} />);

    return { ...result, handleClosed };
}

function getCode() {
    return document.getElementById("admin-elevation-one-time-code") as HTMLInputElement;
}

function getVerify() {
    return document.getElementById("admin-elevation-verify") as HTMLButtonElement;
}

function getCancel() {
    return document.getElementById("admin-elevation-cancel") as HTMLButtonElement;
}

async function enterCode(value = "ABC123") {
    await waitFor(() => expect(getCode()).toBeInTheDocument());
    fireEvent.change(getCode(), { target: { value } });
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
    generateMock.mockResolvedValue({ delete_id: "delete-id" });
    verifyMock.mockResolvedValue("ok");
    deleteMock.mockResolvedValue(true);
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
});

it("generates on open", async () => {
    renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    expect(generateMock).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Administrator Verification")).toBeInTheDocument();
});

it("returns focus to the triggering control when the dialog closes", async () => {
    const trigger = document.createElement("button");

    document.body.appendChild(trigger);
    trigger.focus();

    const { handleClosed, unmount } = renderDialog();

    handleClosed.mockImplementation(() => unmount());

    const other = document.createElement("button");

    document.body.appendChild(other);
    other.focus();

    await enterCode();
    expect(trigger).not.toHaveFocus();

    fireEvent.click(getCancel());

    expect(handleClosed).toHaveBeenCalledWith("cancelled");
    await waitFor(() => expect(trigger).toHaveFocus());

    trigger.remove();
    other.remove();
});

it("does not generate while not opening", () => {
    renderDialog(false);

    expect(generateMock).not.toHaveBeenCalled();
    expect(getCode()).toBeNull();
});

it("the code field always present", async () => {
    renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    expect(
        screen.getByText("A One-Time Code has been sent to your email to verify the administrator session"),
    ).toBeInTheDocument();
});

it("has no password field", async () => {
    renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    expect(document.querySelector("input[type='password']")).toBeNull();
    expect(screen.queryByText("Password")).not.toBeInTheDocument();
    expect(document.querySelectorAll("input")).toHaveLength(1);
});

it("submit sends the code alone and is disabled until it is filled", async () => {
    renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    expect(getVerify()).toBeDisabled();

    await enterCode(" ABC 123 ");
    expect(getVerify()).toBeEnabled();
    fireEvent.click(getVerify());

    await waitFor(() => expect(verifyMock).toHaveBeenCalledWith("ABC123"));
    expect(verifyMock.mock.calls[0]).toEqual(["ABC123"]);
});

it("reports success after the success delay", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const { handleClosed } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() => expect(screen.getByTestId("success-icon")).toBeInTheDocument());
    expect(getVerify()).toBeNull();
    expect(handleClosed).not.toHaveBeenCalled();

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    await act(async () => {
        await vi.advanceTimersByTimeAsync(750);
    });

    expect(handleClosed).toHaveBeenCalledTimes(1);
    expect(handleClosed).toHaveBeenCalledWith("ok");
    expect(deleteMock).not.toHaveBeenCalled();
});

it("clears the success timer when unmounted", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });

    const { handleClosed, unmount } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() => expect(screen.getByTestId("success-icon")).toBeInTheDocument());
    unmount();

    await act(async () => {
        await vi.advanceTimersByTimeAsync(750);
    });

    expect(handleClosed).not.toHaveBeenCalled();
});

it("wrong code keeps the dialog open and clears the code", async () => {
    verifyMock.mockResolvedValue("invalid");

    const { handleClosed } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() =>
        expect(mocks.createErrorNotification).toHaveBeenCalledWith(
            "The One-Time Code either doesn't match the one generated or an unknown error occurred",
        ),
    );
    expect(getCode()).toHaveValue("");
    expect(getCode()).toHaveAttribute("aria-invalid", "true");
    expect(getCode()).toHaveFocus();
    expect(handleClosed).not.toHaveBeenCalled();

    fireEvent.change(getCode(), { target: { value: "X" } });
    expect(getCode()).toHaveAttribute("aria-invalid", "false");
});

it("treats a failed verification as a wrong code", async () => {
    const err = new Error("Network Error");
    verifyMock.mockRejectedValue(err);

    const { handleClosed } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() => expect(getCode()).toHaveValue(""));
    expect(console.error).toHaveBeenCalledWith(err);
    expect(handleClosed).not.toHaveBeenCalled();
});

it("rate limited", async () => {
    verifyMock.mockRejectedValue(new RateLimitedError(30));

    const { handleClosed } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() => expect(mocks.createErrorNotification).toHaveBeenCalledWith("You have made too many requests"));
    expect(getCode()).toHaveValue("");
    expect(getCode()).toBeDisabled();
    expect(getVerify()).toBeDisabled();
    expect(handleClosed).not.toHaveBeenCalled();
});

const forbiddenVerifyCases: { name: string; result: AdminElevationDialogResult }[] = [
    { name: "returns to reauthentication when the code step answers reauthentication", result: "reauthentication" },
    { name: "returns to the second factor when the code step answers second_factor", result: "second_factor" },
];

for (const tc of forbiddenVerifyCases) {
    it(tc.name, async () => {
        verifyMock.mockResolvedValue(tc.result as "reauthentication" | "second_factor");

        const { handleClosed } = renderDialog();
        await enterCode();
        fireEvent.click(getVerify());

        await waitFor(() => expect(handleClosed).toHaveBeenCalledWith(tc.result));
        expect(deleteMock).toHaveBeenCalledWith("delete-id");
        expect(mocks.createErrorNotification).not.toHaveBeenCalled();
    });
}

const forbiddenGenerateCases: { data: unknown; name: string; result: AdminElevationDialogResult }[] = [
    {
        data: { reauthentication: true, second_factor: false },
        name: "closes for reauthentication when generating answers reauthentication",
        result: "reauthentication",
    },
    {
        data: { reauthentication: false, second_factor: true },
        name: "closes for the second factor when generating answers second_factor",
        result: "second_factor",
    },
];

for (const tc of forbiddenGenerateCases) {
    it(tc.name, async () => {
        generateMock.mockRejectedValue(forbidden(tc.data));

        const { handleClosed } = renderDialog();

        await waitFor(() => expect(handleClosed).toHaveBeenCalledWith(tc.result));
        expect(mocks.createErrorNotification).not.toHaveBeenCalled();
        expect(getCode()).toBeNull();
    });
}

it("notifies and closes when generating fails", async () => {
    generateMock.mockRejectedValue(forbidden({ admin_elevation: false }));

    const { handleClosed } = renderDialog();

    await waitFor(() => expect(handleClosed).toHaveBeenCalledWith("cancelled"));
    expect(mocks.createErrorNotification).toHaveBeenCalledWith(
        "Failed to generate the One-Time Code. Please try again later.",
    );
});

it("notifies and closes when generating returns nothing", async () => {
    generateMock.mockResolvedValue(undefined);

    const { handleClosed } = renderDialog();

    await waitFor(() => expect(handleClosed).toHaveBeenCalledWith("cancelled"));
    expect(console.error).toHaveBeenCalledWith(new Error("Failed to load the data."));
});

it("notifies and closes when generating is rate limited", async () => {
    generateMock.mockRejectedValue(new RateLimitedError(7));

    const { handleClosed } = renderDialog();

    await waitFor(() => expect(handleClosed).toHaveBeenCalledWith("cancelled"));
    expect(mocks.createErrorNotification).toHaveBeenCalledWith(
        "You have made too many requests, try again in {{count}} seconds:7",
    );
});

it("cancel revokes the code without ending the administrator session", async () => {
    const { handleClosed } = renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    fireEvent.click(getCancel());

    expect(handleClosed).toHaveBeenCalledWith("cancelled");
    expect(deleteMock).toHaveBeenCalledWith("delete-id");
    expect(deleteAdminSessionElevation).not.toHaveBeenCalled();
});

it("cancels when Escape is pressed", async () => {
    const { handleClosed } = renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    await waitFor(() => expect(handleClosed).toHaveBeenCalledWith("cancelled"));
    expect(deleteMock).toHaveBeenCalledWith("delete-id");
});

it("logs a failure revoking the code", async () => {
    const err = new Error("revoke failed");
    deleteMock.mockRejectedValue(err);

    renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    fireEvent.click(getCancel());

    await waitFor(() => expect(console.error).toHaveBeenCalledWith(err));
});

it("ignores Escape while the verification is pending", async () => {
    let resolveVerify: (_value: "ok") => void = () => undefined;
    verifyMock.mockReturnValueOnce(new Promise((resolve) => (resolveVerify = resolve)));

    const { handleClosed } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    expect(getCancel()).toBeDisabled();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(handleClosed).not.toHaveBeenCalled();
    expect(deleteMock).not.toHaveBeenCalled();

    await act(async () => {
        resolveVerify("ok");
    });

    expect(screen.getByTestId("success-icon")).toBeInTheDocument();
});

it("allows cancelling again after a failed verification", async () => {
    verifyMock.mockRejectedValueOnce(new Error("failed"));

    const { handleClosed } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() => expect(getCancel()).not.toBeDisabled());
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    await waitFor(() => expect(handleClosed).toHaveBeenCalledWith("cancelled"));
    expect(deleteMock).toHaveBeenCalledWith("delete-id");
});

it("revokes the code when unmounted before it is verified", async () => {
    const { unmount } = renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    unmount();

    expect(deleteMock).toHaveBeenCalledTimes(1);
    expect(deleteMock).toHaveBeenCalledWith("delete-id");
});

it("does not revoke the code again when unmounted after cancelling", async () => {
    const { unmount } = renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    fireEvent.click(getCancel());
    unmount();

    expect(deleteMock).toHaveBeenCalledTimes(1);
});

it("does not revoke the code when unmounted after it is verified", async () => {
    const { unmount } = renderDialog();
    await enterCode();
    fireEvent.click(getVerify());

    await waitFor(() => expect(screen.getByTestId("success-icon")).toBeInTheDocument());
    unmount();

    expect(deleteMock).not.toHaveBeenCalled();
});

it("does not revoke anything when unmounted before a code is generated", () => {
    generateMock.mockReturnValueOnce(new Promise(() => undefined));

    const { unmount } = renderDialog();
    unmount();

    expect(deleteMock).not.toHaveBeenCalled();
});

it("verifies on Enter", async () => {
    renderDialog();
    await enterCode();

    fireEvent.keyDown(getCode(), { key: "Enter" });

    await waitFor(() => expect(verifyMock).toHaveBeenCalledWith("ABC123"));
});

it("flags an empty code on Enter", async () => {
    renderDialog();

    await waitFor(() => expect(getCode()).toBeInTheDocument());
    fireEvent.keyDown(getCode(), { key: "Enter" });

    expect(getCode()).toHaveAttribute("aria-invalid", "true");
    expect(verifyMock).not.toHaveBeenCalled();
});

it("ignores keys other than Enter", async () => {
    renderDialog();
    await enterCode();

    fireEvent.keyDown(getCode(), { key: "a" });

    expect(verifyMock).not.toHaveBeenCalled();
});

it("refocuses the code once it is enabled again after a failure", async () => {
    verifyMock.mockResolvedValue("invalid");

    renderDialog();
    await enterCode();

    act(() => getVerify().focus());
    fireEvent.click(getVerify());

    await waitFor(() => expect(mocks.createErrorNotification).toHaveBeenCalled());
    await waitFor(() => expect(getCode()).toHaveFocus());
});
