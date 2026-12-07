// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { AssertionResult, WebAuthnTouchState } from "@models/WebAuthn";
import { getWebAuthnOptions, getWebAuthnResult, postWebAuthnResponse } from "@services/WebAuthn";
import SecondFactorMethodWebAuthn from "@views/Settings/Common/SecondFactorMethodWebAuthn";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@services/WebAuthn", () => ({
    cancelWebAuthnCeremony: vi.fn(),
    getWebAuthnOptions: vi.fn(),
    getWebAuthnResult: vi.fn(),
    isWebAuthnSupported: () => true,
    postWebAuthnResponse: vi.fn(),
}));

vi.mock("@components/WebAuthnTryIcon", () => ({
    default: (props: any) => (
        <div
            data-testid="webauthn-try-icon"
            data-state={props.webauthnTouchState}
            data-timeout={props.ceremony ? String(props.ceremony.timeout) : "none"}
        >
            <button data-testid="retry" onClick={() => props.onRetryClick()} />
        </div>
    ),
}));

const getOptionsMock = vi.mocked(getWebAuthnOptions);
const getResultMock = vi.mocked(getWebAuthnResult);
const postResponseMock = vi.mocked(postWebAuthnResponse);

const options = { challenge: "challenge" } as any;
const assertionResponse = { id: "credential-id" };

function renderMethod(onSecondFactorSuccess = vi.fn()) {
    return {
        ...render(<SecondFactorMethodWebAuthn onSecondFactorSuccess={onSecondFactorSuccess} />),
        onSecondFactorSuccess,
    };
}

function expectState(state: WebAuthnTouchState) {
    return waitFor(() => expect(screen.getByTestId("webauthn-try-icon")).toHaveAttribute("data-state", String(state)));
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
    getOptionsMock.mockResolvedValue({ options, status: 200 } as any);
    getResultMock.mockResolvedValue({ response: assertionResponse, result: AssertionResult.Success } as any);
    postResponseMock.mockResolvedValue({ data: { status: "OK" }, status: 200 } as any);
});

afterEach(() => {
    vi.restoreAllMocks();
});

describe("rendering", () => {
    it("renders WebAuthnTryIcon", async () => {
        renderMethod();
        expect(screen.getByTestId("webauthn-try-icon")).toBeInTheDocument();
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalled());
    });

    it("starts the countdown with the challenge timeout", async () => {
        getOptionsMock.mockResolvedValue({ options: { ...options, timeout: 30000 }, status: 200 } as any);
        getResultMock.mockReturnValue(new Promise(() => {}) as any);

        render(<SecondFactorMethodWebAuthn onSecondFactorSuccess={vi.fn()} />);

        await waitFor(() => expect(screen.getByTestId("webauthn-try-icon")).toHaveAttribute("data-timeout", "30000"));
    });

    it("starts the assertion automatically", async () => {
        renderMethod();
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));
    });
});

describe("assertion", () => {
    it("does not abort the security key assertion on unmount", async () => {
        postResponseMock.mockReturnValue(new Promise(() => {}) as any);

        const { unmount } = renderMethod();

        await waitFor(() => expect(postResponseMock).toHaveBeenCalledTimes(1));

        const signal = postResponseMock.mock.calls[0][6];

        unmount();

        expect(signal?.aborted).not.toBe(true);
    });

    it("ignores the security key assertion response after unmount", async () => {
        let resolve: (value: unknown) => void = () => {};
        postResponseMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        const { onSecondFactorSuccess, unmount } = renderMethod();

        await waitFor(() => expect(postResponseMock).toHaveBeenCalledTimes(1));

        unmount();

        await act(async () => {
            resolve({ data: { status: "OK" }, status: 200 });
        });

        expect(onSecondFactorSuccess).not.toHaveBeenCalled();
    });

    it("completes the assertion and reports success", async () => {
        const { onSecondFactorSuccess } = renderMethod();

        await waitFor(() => expect(onSecondFactorSuccess).toHaveBeenCalled());
        expect(getResultMock).toHaveBeenCalledWith(options);
        expect(postResponseMock).toHaveBeenCalledWith(assertionResponse);
    });

    it("reports in progress while posting the response", async () => {
        let resolve: (value: unknown) => void = () => {};
        postResponseMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        renderMethod();

        await expectState(WebAuthnTouchState.InProgress);

        resolve({ data: { status: "OK" }, status: 200 });
        await waitFor(() => expect(postResponseMock).toHaveBeenCalled());
    });

    it("fails on a non-200 options response", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 400 } as any);

        const { onSecondFactorSuccess } = renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(console.error).toHaveBeenCalledWith(
            expect.objectContaining({ message: "Unable to start sign in with your passkey or security key" }),
        );
        expect(onSecondFactorSuccess).not.toHaveBeenCalled();
    });

    it("fails on an empty options payload", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 200 } as any);

        renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(getResultMock).not.toHaveBeenCalled();
    });

    it("fails when the user cancels the assertion", async () => {
        getResultMock.mockResolvedValue({ result: AssertionResult.FailureUserConsent } as any);

        renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(console.error).toHaveBeenCalledWith(
            expect.objectContaining({ message: "The request timed out or was cancelled" }),
        );
    });

    it("fails when the browser returns no attestation data", async () => {
        getResultMock.mockResolvedValue({ response: null, result: AssertionResult.Success } as any);

        renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(console.error).toHaveBeenCalledWith(
            expect.objectContaining({
                message: "Your browser did not return a response from your passkey or security key",
            }),
        );
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("fails when the server rejects the key", async () => {
        postResponseMock.mockResolvedValue({ data: { status: "KO" }, status: 200 } as any);

        const { onSecondFactorSuccess } = renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(console.error).toHaveBeenCalledWith(
            expect.objectContaining({ message: "Your passkey or security key could not be verified" }),
        );
        expect(onSecondFactorSuccess).not.toHaveBeenCalled();
    });

    it("fails on a non-200 response status", async () => {
        postResponseMock.mockResolvedValue({ data: { status: "OK" }, status: 401 } as any);

        renderMethod();

        await expectState(WebAuthnTouchState.Failure);
    });

    it("fails on an unexpected error", async () => {
        getOptionsMock.mockRejectedValue(new Error("boom"));

        renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(console.error).toHaveBeenCalled();
    });

    it("stays silent when the request is cancelled", async () => {
        getOptionsMock.mockRejectedValue({ __CANCEL__: true });

        renderMethod();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalled());
        expect(console.error).not.toHaveBeenCalled();
        expect(screen.getByTestId("webauthn-try-icon")).toHaveAttribute(
            "data-state",
            String(WebAuthnTouchState.WaitTouch),
        );
    });
});

describe("retry", () => {
    it("restarts the assertion", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 400 } as any);

        renderMethod();

        await expectState(WebAuthnTouchState.Failure);
        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        fireEvent.click(screen.getByTestId("retry"));

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(2));
    });
});
