// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { postFirstFactorReauthenticate } from "@services/Password";
import ReauthenticationPasswordForm from "@views/Settings/Common/ReauthenticationPasswordForm";

const mocks = vi.hoisted(() => ({ createErrorNotification: vi.fn() }));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({ createErrorNotification: mocks.createErrorNotification }),
}));

vi.mock("@services/Password", () => ({
    postFirstFactorReauthenticate: vi.fn(),
}));

const postMock = vi.mocked(postFirstFactorReauthenticate);

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
});

function typePassword(value: string) {
    fireEvent.change(document.getElementById("reauthenticate-password-textfield") as HTMLInputElement, {
        target: { value },
    });
}

it("rejects an empty password without a request", async () => {
    const onAuthenticationSuccess = vi.fn();
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={onAuthenticationSuccess} />);

    await act(async () => {
        fireEvent.click(document.getElementById("reauthenticate-button") as HTMLButtonElement);
    });

    expect(postMock).not.toHaveBeenCalled();
    expect(onAuthenticationSuccess).not.toHaveBeenCalled();
});

it("posts the password and reports success", async () => {
    postMock.mockResolvedValue({} as any);
    const onAuthenticationSuccess = vi.fn();
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={onAuthenticationSuccess} />);

    typePassword("secret");

    await act(async () => {
        fireEvent.click(document.getElementById("reauthenticate-button") as HTMLButtonElement);
    });

    expect(postMock).toHaveBeenCalledWith("secret");
    expect(onAuthenticationSuccess).toHaveBeenCalledOnce();
});

it("shows Incorrect password and clears the field on failure", async () => {
    postMock.mockRejectedValue(new Error("bad"));
    const onAuthenticationSuccess = vi.fn();
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={onAuthenticationSuccess} />);

    typePassword("wrong");

    await act(async () => {
        fireEvent.click(document.getElementById("reauthenticate-button") as HTMLButtonElement);
    });

    expect(mocks.createErrorNotification).toHaveBeenCalledWith("Incorrect password");
    expect(onAuthenticationSuccess).not.toHaveBeenCalled();
    expect(screen.getByDisplayValue("")).toBeInTheDocument();
});

it("submits on Enter", async () => {
    postMock.mockResolvedValue({} as any);
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    typePassword("secret");

    await act(async () => {
        fireEvent.keyDown(document.getElementById("reauthenticate-password-textfield") as HTMLInputElement, {
            key: "Enter",
        });
    });

    expect(postMock).toHaveBeenCalledWith("secret");
});

it("focuses the password field after mounting", () => {
    vi.useFakeTimers();

    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    act(() => {
        vi.advanceTimersByTime(10);
    });

    expect(document.activeElement).toBe(document.getElementById("reauthenticate-password-textfield"));
});

it("ignores keys other than Enter", async () => {
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    typePassword("secret");

    await act(async () => {
        fireEvent.keyDown(document.getElementById("reauthenticate-password-textfield") as HTMLInputElement, {
            key: "a",
        });
    });

    expect(postMock).not.toHaveBeenCalled();
});

it("does not submit the form natively", () => {
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    const event = new Event("submit", { bubbles: true, cancelable: true });

    fireEvent(document.getElementById("form-reauthenticate-password") as HTMLFormElement, event);

    expect(event.defaultPrevented).toBe(true);
    expect(postMock).not.toHaveBeenCalled();
});

it("toggles the password visibility", () => {
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    const field = document.getElementById("reauthenticate-password-textfield") as HTMLInputElement;

    expect(field.type).toBe("password");

    fireEvent.click(screen.getByLabelText("Toggle password visibility"));

    expect(field.type).toBe("text");
});

it("rejects a password longer than the maximum bytes without a request", async () => {
    const onAuthenticationSuccess = vi.fn();
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={onAuthenticationSuccess} />);

    // Focusing the field clears the error, so the delayed focus after mounting has to happen before the submit.
    await waitFor(() => expect(document.getElementById("reauthenticate-password-textfield")).toHaveFocus());

    typePassword("é".repeat(129));

    await act(async () => {
        fireEvent.click(document.getElementById("reauthenticate-button") as HTMLButtonElement);
    });

    expect(postMock).not.toHaveBeenCalled();
    expect(onAuthenticationSuccess).not.toHaveBeenCalled();
    expect(mocks.createErrorNotification).toHaveBeenCalledWith("The password must not be longer than {{max}} bytes");
    expect(document.getElementById("reauthenticate-password-textfield")).toHaveAttribute("aria-invalid", "true");
});

it("posts a password of exactly the maximum bytes", async () => {
    postMock.mockResolvedValue({} as any);
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    typePassword("é".repeat(128));

    await act(async () => {
        fireEvent.click(document.getElementById("reauthenticate-button") as HTMLButtonElement);
    });

    expect(postMock).toHaveBeenCalledWith("é".repeat(128));
});

it("refocuses the password once it is enabled again after a failure", async () => {
    postMock.mockRejectedValue(new Error("bad"));
    render(<ReauthenticationPasswordForm onAuthenticationSuccess={vi.fn()} />);

    const password = document.getElementById("reauthenticate-password-textfield") as HTMLInputElement;
    const button = document.getElementById("reauthenticate-button") as HTMLButtonElement;

    await waitFor(() => expect(password).toHaveFocus());

    typePassword("wrong");
    button.focus();

    await act(async () => {
        fireEvent.click(button);
    });

    expect(password).toHaveFocus();
});
