// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";

import { ReauthenticationMethod, ReauthenticationRequirement } from "@services/UserSessionElevation";
import ReauthenticationDialog from "@views/Settings/Common/ReauthenticationDialog";

const mocks = vi.hoisted(() => ({ supportsWebAuthn: true }));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@simplewebauthn/browser", () => ({
    browserSupportsWebAuthn: () => mocks.supportsWebAuthn,
}));

vi.mock("@components/UI/Dialog", () => ({
    Dialog: (props: any) =>
        props.open ? (
            <div data-testid="dialog">
                <button data-testid="dialog-open-change-close" onClick={() => props.onOpenChange(false)} />
                {props.children}
            </div>
        ) : null,
    DialogContent: (props: any) => <div>{props.children}</div>,
    DialogDescription: (props: any) => <div>{props.children}</div>,
    DialogFooter: (props: any) => <div>{props.children}</div>,
    DialogHeader: (props: any) => <div>{props.children}</div>,
    DialogTitle: (props: any) => <div>{props.children}</div>,
}));

vi.mock("@components/SuccessIcon", () => ({
    default: () => <div data-testid="success-icon" />,
}));

vi.mock("@views/LoadingPage/LoadingPage", () => ({
    default: () => <div data-testid="loading-page" />,
}));

vi.mock("@views/Settings/Common/ReauthenticationPasswordForm", () => ({
    default: (props: any) => (
        <div data-testid="password-form">
            <button data-testid="password-success" onClick={() => props.onAuthenticationSuccess()} />
        </div>
    ),
}));

vi.mock("@views/Settings/Common/SecondFactorMethodOneTimePassword", () => ({
    default: (props: any) => (
        <div data-testid="method-otp">
            <button data-testid="otp-success" onClick={() => props.onSecondFactorSuccess()} />
        </div>
    ),
}));

vi.mock("@views/Settings/Common/SecondFactorMethodWebAuthn", () => ({
    default: (props: any) => (
        <div data-testid="method-webauthn">
            <button data-testid="webauthn-success" onClick={() => props.onSecondFactorSuccess()} />
        </div>
    ),
}));

vi.mock("@views/Settings/Common/SecondFactorMethodMobilePush", () => ({
    default: (props: any) => (
        <div data-testid="method-push">
            <button data-testid="push-success" onClick={() => props.onSecondFactorSuccess()} />
        </div>
    ),
}));

function elevation(methods: ReauthenticationMethod[], required = true): ReauthenticationRequirement {
    return { reauthentication_methods: methods, require_reauthentication: required };
}

const info = { has_duo: false, has_totp: true, has_webauthn: true } as any;

function renderDialog(props: Partial<{ elevation: ReauthenticationRequirement; info: any; opening: boolean }> = {}) {
    const handleClosed = vi.fn();
    const handleOpened = vi.fn();
    const merged = { elevation: elevation(["password"]), info, opening: true, ...props, handleClosed, handleOpened };

    return { ...render(<ReauthenticationDialog {...merged} />), handleClosed, handleOpened };
}

beforeEach(() => {
    mocks.supportsWebAuthn = true;
});

afterEach(() => {
    vi.useRealTimers();
});

it("closes at once with success when nothing is required", () => {
    const { handleClosed, handleOpened } = renderDialog({ elevation: elevation([], false) });

    expect(handleClosed).toHaveBeenCalledWith(true, false);
    expect(handleOpened).not.toHaveBeenCalled();
});

it("waits for the elevation to load", () => {
    const { handleClosed, handleOpened } = renderDialog({ elevation: undefined });

    expect(handleClosed).not.toHaveBeenCalled();
    expect(handleOpened).not.toHaveBeenCalled();
});

it("does nothing while not opening", () => {
    const { handleClosed, handleOpened } = renderDialog({ opening: false });

    expect(handleClosed).not.toHaveBeenCalled();
    expect(handleOpened).not.toHaveBeenCalled();
});

it("selects the only option automatically", () => {
    const { handleOpened } = renderDialog({ elevation: elevation(["password"]) });

    expect(handleOpened).toHaveBeenCalledOnce();
    expect(screen.getByTestId("password-form")).toBeInTheDocument();
});

it("offers the password and each registered method", () => {
    renderDialog({ elevation: elevation(["password", "second_factor"]) });

    expect(screen.getByText("Password")).toBeInTheDocument();
    expect(screen.getByText("One-Time Password")).toBeInTheDocument();
    expect(screen.getByText("WebAuthn")).toBeInTheDocument();
    expect(screen.queryByText("Mobile Push")).not.toBeInTheDocument();
});

it("never offers the password when only second factor is allowed", () => {
    renderDialog({ elevation: elevation(["second_factor"]) });

    expect(screen.queryByText("Password")).not.toBeInTheDocument();
    expect(screen.getByText("One-Time Password")).toBeInTheDocument();
    expect(screen.getByText("WebAuthn")).toBeInTheDocument();
});

it("omits WebAuthn when the browser does not support it", async () => {
    mocks.supportsWebAuthn = false;

    renderDialog({ elevation: elevation(["second_factor"]) });

    expect(screen.queryByText("WebAuthn")).not.toBeInTheDocument();
    expect(await screen.findByTestId("method-otp")).toBeInTheDocument();
});

it("shows the selected method", async () => {
    renderDialog({ elevation: elevation(["password", "second_factor"]) });

    fireEvent.click(screen.getByText("One-Time Password"));

    expect(await screen.findByTestId("method-otp")).toBeInTheDocument();
});

it("shows the no methods message", () => {
    renderDialog({
        elevation: elevation(["second_factor"]),
        info: { has_duo: false, has_totp: false, has_webauthn: false },
    });

    expect(screen.getByText("There are no methods available to authenticate again")).toBeInTheDocument();
});

it("reports success after a method succeeds", () => {
    vi.useFakeTimers();

    const { handleClosed } = renderDialog({ elevation: elevation(["password"]) });

    fireEvent.click(screen.getByTestId("password-success"));

    expect(screen.getByTestId("success-icon")).toBeInTheDocument();

    act(() => {
        vi.advanceTimersByTime(1500);
    });

    expect(handleClosed).toHaveBeenCalledWith(true, true);
});

it("reports failure on cancel", () => {
    const { handleClosed } = renderDialog({ elevation: elevation(["password", "second_factor"]) });

    fireEvent.click(screen.getByText("Cancel"));

    expect(handleClosed).toHaveBeenCalledWith(false, false);
});

it("offers Mobile Push when Duo is registered", async () => {
    renderDialog({
        elevation: elevation(["second_factor"]),
        info: { has_duo: true, has_totp: false, has_webauthn: false },
    });

    expect(await screen.findByTestId("method-push")).toBeInTheDocument();
});

it("shows each selected second factor method", async () => {
    const all = { has_duo: true, has_totp: true, has_webauthn: true };

    const first = renderDialog({ elevation: elevation(["second_factor"]), info: all });
    expect(screen.getByText("Mobile Push")).toBeInTheDocument();
    fireEvent.click(screen.getByText("WebAuthn"));
    expect(await screen.findByTestId("method-webauthn")).toBeInTheDocument();
    first.unmount();

    renderDialog({ elevation: elevation(["second_factor"]), info: all });
    fireEvent.click(screen.getByText("Mobile Push"));
    expect(await screen.findByTestId("method-push")).toBeInTheDocument();
});

it("shows the loading page until the user information loads", () => {
    const { handleOpened } = renderDialog({ elevation: elevation(["password"]), info: undefined });

    expect(handleOpened).toHaveBeenCalledOnce();
    expect(screen.getByTestId("loading-page")).toBeInTheDocument();
});

it("ignores cancel while closing", () => {
    vi.useFakeTimers();

    const { handleClosed } = renderDialog({ elevation: elevation(["password"]) });

    fireEvent.click(screen.getByTestId("password-success"));
    fireEvent.click(screen.getByTestId("dialog-open-change-close"));

    expect(handleClosed).not.toHaveBeenCalled();

    act(() => {
        vi.advanceTimersByTime(1500);
    });

    expect(handleClosed).toHaveBeenCalledOnce();
    expect(handleClosed).toHaveBeenCalledWith(true, true);
});

it("reports failure when the dialog is dismissed", () => {
    const { handleClosed } = renderDialog({ elevation: elevation(["password", "second_factor"]) });

    fireEvent.click(screen.getByTestId("dialog-open-change-close"));

    expect(handleClosed).toHaveBeenCalledWith(false, false);
});

it("does not report after unmounting while closing", () => {
    vi.useFakeTimers();

    const { handleClosed, unmount } = renderDialog({ elevation: elevation(["password"]) });

    fireEvent.click(screen.getByTestId("password-success"));
    unmount();

    act(() => {
        vi.advanceTimersByTime(1500);
    });

    expect(handleClosed).not.toHaveBeenCalled();
});

it("accepts a status that is not a user elevation", () => {
    const requirement: ReauthenticationRequirement = {
        reauthentication_methods: ["password"],
        require_reauthentication: true,
    };
    const handleClosed = vi.fn();
    const handleOpened = vi.fn();

    render(
        <ReauthenticationDialog
            elevation={requirement}
            info={info}
            opening={true}
            handleClosed={handleClosed}
            handleOpened={handleOpened}
        />,
    );

    expect(handleOpened).toHaveBeenCalledOnce();
    expect(handleClosed).not.toHaveBeenCalled();
    expect(screen.getByTestId("password-form")).toBeInTheDocument();
});
