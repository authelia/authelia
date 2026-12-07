// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { AssertionResult } from "@models/WebAuthn";
import { getWebAuthnPasskeyOptions, getWebAuthnResult, postWebAuthnPasskeyResponse } from "@services/WebAuthn";
import PasskeyForm from "@views/LoginPortal/FirstFactor/PasskeyForm";

const mocks = vi.hoisted(() => ({
    autofillPending: null as null | Promise<boolean>,
    autofillSupported: false,
    cancelCeremony: vi.fn(),
    queryParams: {} as Record<string, null | string>,
}));

vi.mock("@simplewebauthn/browser", () => ({
    browserSupportsWebAuthnAutofill: () => mocks.autofillPending ?? Promise.resolve(mocks.autofillSupported),
    WebAuthnAbortService: { cancelCeremony: mocks.cancelCeremony },
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@hooks/QueryParam", () => ({
    useQueryParam: (name: string) => mocks.queryParams[name] ?? null,
}));

vi.mock("@hooks/Flow", () => ({
    useFlow: () => ({ flow: "flow", id: "flow-id", subflow: "subflow" }),
}));

vi.mock("@services/WebAuthn", () => ({
    getWebAuthnPasskeyOptions: vi.fn(),
    getWebAuthnResult: vi.fn(),
    postWebAuthnPasskeyResponse: vi.fn(),
}));

vi.mock("@components/PasskeyIcon", () => ({
    default: () => <span data-testid="passkey-icon" />,
}));

const getOptionsMock = vi.mocked(getWebAuthnPasskeyOptions);
const getResultMock = vi.mocked(getWebAuthnResult);
const postResponseMock = vi.mocked(postWebAuthnPasskeyResponse);

const options = { challenge: "challenge" } as any;
const assertionResponse = { id: "credential-id" };

const defaultProps = {
    disabled: false,
    onAuthenticationError: vi.fn(),
    onAuthenticationStart: vi.fn(),
    onAuthenticationStop: vi.fn(),
    onAuthenticationSuccess: vi.fn(),
    rememberMe: false,
};

function renderForm(props: Partial<typeof defaultProps> = {}) {
    const merged = {
        ...defaultProps,
        onAuthenticationError: vi.fn(),
        onAuthenticationStart: vi.fn(),
        onAuthenticationStop: vi.fn(),
        onAuthenticationSuccess: vi.fn(),
        ...props,
    };

    return { ...render(<PasskeyForm {...merged} />), props: merged };
}

function pending() {
    return new Promise(() => {}) as any;
}

function setVisibility(state: DocumentVisibilityState, dispatch = true) {
    vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);

    if (dispatch) document.dispatchEvent(new Event("visibilitychange"));
}

function getButton() {
    return document.getElementById("passkey-sign-in-button") as HTMLButtonElement;
}

function getRememberMeDialog() {
    return document.getElementById("remember-me-dialog");
}

async function answerRememberMe(rememberMe: boolean) {
    const id = rememberMe ? "dialog-remember-me-yes" : "dialog-remember-me-no";

    await waitFor(() => expect(document.getElementById(id)).toBeInTheDocument());

    fireEvent.click(document.getElementById(id) as HTMLButtonElement);
}

beforeEach(() => {
    vi.clearAllMocks();
    mocks.autofillPending = null;
    mocks.autofillSupported = false;
    mocks.queryParams = {};
    vi.spyOn(console, "error").mockImplementation(() => {});
    getOptionsMock.mockResolvedValue({ options, status: 200 } as any);
    getResultMock.mockResolvedValue({ response: assertionResponse, result: AssertionResult.Success } as any);
    postResponseMock.mockResolvedValue({
        data: { data: { redirect: "https://example.com" }, status: "OK" },
        status: 200,
    } as any);
});

afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
});

describe("rendering", () => {
    it("renders passkey sign in button", () => {
        renderForm();
        expect(screen.getByText("Sign in with a passkey")).toBeInTheDocument();
        expect(screen.getByText("or")).toBeInTheDocument();
        expect(screen.getByTestId("passkey-icon")).toBeInTheDocument();
    });

    it("renders button as disabled when disabled prop is true", () => {
        renderForm({ disabled: true });
        expect(getButton()).toBeDisabled();
    });
});

describe("sign in", () => {
    it("does not abort the passkey sign-in on unmount", async () => {
        postResponseMock.mockReturnValue(new Promise(() => {}) as any);

        const { unmount } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(postResponseMock).toHaveBeenCalledTimes(1));

        const signal = postResponseMock.mock.calls[0][7];

        unmount();

        expect(signal?.aborted).not.toBe(true);
    });

    it("ignores the passkey sign-in response after unmount", async () => {
        let resolve: (value: unknown) => void = () => {};
        postResponseMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        const { props, unmount } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(postResponseMock).toHaveBeenCalledTimes(1));

        unmount();

        await act(async () => {
            resolve({ data: { status: "OK" }, status: 200 });
        });

        expect(props.onAuthenticationSuccess).not.toHaveBeenCalled();
    });

    it("marks the button busy while signing in", async () => {
        let resolve: (value: unknown) => void = () => {};
        getResultMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        renderForm();

        expect(getButton()).toHaveAttribute("aria-busy", "false");

        fireEvent.click(getButton());

        await waitFor(() => expect(getButton()).toHaveAttribute("aria-busy", "true"));

        resolve({ response: { id: "credential-id" }, result: AssertionResult.Success });

        await waitFor(() => expect(getButton()).toHaveAttribute("aria-busy", "false"));
    });

    it("completes the passkey assertion and reports success", async () => {
        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationSuccess).toHaveBeenCalledWith("https://example.com"));
        expect(props.onAuthenticationStart).toHaveBeenCalled();
        expect(props.onAuthenticationStop).toHaveBeenCalled();
        expect(getResultMock).toHaveBeenCalledWith(options, false);
        expect(getOptionsMock).toHaveBeenCalledWith(expect.anything(), false);
    });

    it("forwards the remember me flag, redirection URL and request method", async () => {
        mocks.queryParams = { rd: "https://app.example.com", rm: "GET" };

        renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await answerRememberMe(true);

        await waitFor(() =>
            expect(postResponseMock).toHaveBeenCalledWith(
                assertionResponse,
                true,
                "https://app.example.com",
                "GET",
                "flow-id",
                "flow",
                "subflow",
            ),
        );
    });

    it("reports success with no redirect when the response carries no data", async () => {
        postResponseMock.mockResolvedValue({ data: { data: null, status: "OK" }, status: 200 } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationSuccess).toHaveBeenCalledWith(undefined));
    });

    it("ignores a second click while a sign in is in flight", async () => {
        let resolve: (value: unknown) => void = () => {};
        getOptionsMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        renderForm();

        fireEvent.click(getButton());
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        fireEvent.click(getButton());
        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        resolve({ options, status: 200 });
        await waitFor(() => expect(getResultMock).toHaveBeenCalled());
    });
});

describe("failures", () => {
    it("reports a non-200 options response", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 500 } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "Unable to start sign in with your passkey or security key" }),
            ),
        );
        expect(props.onAuthenticationStop).toHaveBeenCalled();
        expect(getResultMock).not.toHaveBeenCalled();
    });

    it("reports an empty options payload", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 200 } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "Unable to start sign in with your passkey or security key" }),
            ),
        );
    });

    it("reports a cancelled assertion", async () => {
        getResultMock.mockResolvedValue({ result: AssertionResult.FailureUserConsent } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "The request timed out or was cancelled" }),
            ),
        );
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("stays silent when the ceremony is aborted", async () => {
        getResultMock.mockResolvedValue({ result: AssertionResult.FailureAborted } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationStop).toHaveBeenCalled());
        expect(props.onAuthenticationError).not.toHaveBeenCalled();
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("reports an unrecognized device", async () => {
        getResultMock.mockResolvedValue({ result: AssertionResult.FailureUnrecognized } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "This device is not registered" }),
            ),
        );
    });

    it("reports a missing attestation response", async () => {
        getResultMock.mockResolvedValue({ response: null, result: AssertionResult.Success } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({
                    message: "Your browser did not return a response from your passkey or security key",
                }),
            ),
        );
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("reports a rejected security key on a non-OK payload", async () => {
        postResponseMock.mockResolvedValue({ data: { status: "KO" }, status: 200 } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "Your passkey or security key could not be verified" }),
            ),
        );
        expect(props.onAuthenticationSuccess).not.toHaveBeenCalled();
    });

    it("reports a rejected security key on a non-200 status", async () => {
        postResponseMock.mockResolvedValue({ data: { status: "OK" }, status: 401 } as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "Your passkey or security key could not be verified" }),
            ),
        );
    });

    it("reports an unexpected error", async () => {
        getOptionsMock.mockRejectedValue(new Error("boom"));

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "Unable to start sign in with your passkey or security key" }),
            ),
        );
        expect(console.error).toHaveBeenCalled();
    });

    it("stays silent when the request is cancelled", async () => {
        getOptionsMock.mockRejectedValue({ __CANCEL__: true });

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationStop).toHaveBeenCalled());
        expect(props.onAuthenticationError).not.toHaveBeenCalled();
        expect(console.error).not.toHaveBeenCalled();
    });
});

describe("conditional mediation", () => {
    it("does not start a ceremony when the browser does not support autofill", async () => {
        renderForm();

        await waitFor(() => expect(getButton()).toBeInTheDocument());

        expect(getOptionsMock).not.toHaveBeenCalled();
    });

    it("starts a conditional ceremony on mount when autofill is supported", async () => {
        mocks.autofillSupported = true;

        renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledWith(expect.anything(), true));
        expect(getResultMock).toHaveBeenCalledWith(options, true);
    });

    it("stays idle until the user picks a credential", async () => {
        mocks.autofillSupported = true;

        let resolve: (value: unknown) => void = () => {};
        getResultMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        const { props } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalled());

        expect(props.onAuthenticationStart).not.toHaveBeenCalled();

        resolve({ response: assertionResponse, result: AssertionResult.Success });

        await waitFor(() => expect(props.onAuthenticationStart).toHaveBeenCalled());
    });

    it("completes the sign in when the user picks a credential from autofill", async () => {
        mocks.autofillSupported = true;

        const { props } = renderForm();

        await waitFor(() => expect(props.onAuthenticationSuccess).toHaveBeenCalledWith("https://example.com"));
        expect(props.onAuthenticationStart).toHaveBeenCalled();
        expect(props.onAuthenticationStop).toHaveBeenCalled();
    });

    it("prompts for remember me once a credential is picked from autofill", async () => {
        mocks.autofillSupported = true;

        renderForm({ rememberMe: true });

        await answerRememberMe(true);

        await waitFor(() => expect(postResponseMock).toHaveBeenCalled());
        expect(postResponseMock.mock.calls[0][1]).toBe(true);
    });

    it("stays silent when the ceremony is superseded or dismissed", async () => {
        mocks.autofillSupported = true;
        getResultMock.mockResolvedValue({ result: AssertionResult.FailureUserConsent } as any);

        const { props } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalled());

        expect(props.onAuthenticationError).not.toHaveBeenCalled();
        expect(props.onAuthenticationStart).not.toHaveBeenCalled();
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("stays silent when the options request fails", async () => {
        mocks.autofillSupported = true;
        getOptionsMock.mockResolvedValue({ options: null, status: 500 } as any);

        const { props } = renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalled());

        expect(props.onAuthenticationError).not.toHaveBeenCalled();
        expect(getResultMock).not.toHaveBeenCalled();
    });

    it("stays silent when the options request throws", async () => {
        mocks.autofillSupported = true;
        getOptionsMock.mockRejectedValue(new Error("boom"));

        const { props } = renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalled());

        expect(props.onAuthenticationError).not.toHaveBeenCalled();
    });

    it("reports a server rejection once the user has picked a credential", async () => {
        mocks.autofillSupported = true;
        getResultMock
            .mockResolvedValueOnce({ response: assertionResponse, result: AssertionResult.Success } as any)
            .mockReturnValue(pending());
        postResponseMock.mockResolvedValue({ data: { status: "KO" }, status: 200 } as any);

        const { props } = renderForm();

        await waitFor(() =>
            expect(props.onAuthenticationError).toHaveBeenCalledWith(
                expect.objectContaining({ message: "Your passkey or security key could not be verified" }),
            ),
        );
    });

    it("does not clear the busy state of an explicit ceremony that superseded it", async () => {
        mocks.autofillSupported = true;

        let rejectConditional: (reason?: unknown) => void = () => {};
        let resolveExplicit: (value: unknown) => void = () => {};

        getResultMock
            .mockReturnValueOnce(new Promise((_, reject) => (rejectConditional = reject)) as any)
            .mockReturnValueOnce(new Promise((r) => (resolveExplicit = r)) as any);

        const { props } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationStart).toHaveBeenCalled());

        // The browser aborts the conditional ceremony as soon as the explicit one starts.
        rejectConditional(new DOMException("aborted", "AbortError"));

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));

        expect(props.onAuthenticationStop).not.toHaveBeenCalled();

        resolveExplicit({ response: assertionResponse, result: AssertionResult.Success });

        await waitFor(() => expect(props.onAuthenticationSuccess).toHaveBeenCalled());
    });

    it("does not start a ceremony when the component unmounts first", async () => {
        mocks.autofillSupported = true;

        const { unmount } = renderForm();

        unmount();

        await waitFor(() => expect(getOptionsMock).not.toHaveBeenCalled());
    });

    it("does not start when an explicit ceremony began while autofill support was being checked", async () => {
        let resolveAutofill: (value: boolean) => void = () => {};
        mocks.autofillPending = new Promise((r) => (resolveAutofill = r));

        getResultMock.mockReturnValue(new Promise(() => {}) as any);

        const { props } = renderForm();

        fireEvent.click(getButton());

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        resolveAutofill(true);

        await mocks.autofillPending;
        await new Promise((r) => setTimeout(r, 0));

        expect(getOptionsMock).toHaveBeenCalledTimes(1);
        expect(getOptionsMock).toHaveBeenCalledWith(expect.anything(), false);
        expect(props.onAuthenticationStop).not.toHaveBeenCalled();
    });

    it("cancels any pending ceremony when the component unmounts", () => {
        const { unmount } = renderForm();

        expect(mocks.cancelCeremony).not.toHaveBeenCalled();

        unmount();

        expect(mocks.cancelCeremony).toHaveBeenCalledTimes(1);
    });
});

describe("conditional mediation rearm", () => {
    const timedOptions = { challenge: "challenge", timeout: 60000 } as any;

    beforeEach(() => {
        mocks.autofillSupported = true;
        vi.useFakeTimers({ shouldAdvanceTime: true });
        getOptionsMock.mockResolvedValue({ options: timedOptions, status: 200 } as any);
        getResultMock.mockReturnValue(pending());
    });

    const advance = async (ms: number) => {
        await act(async () => {
            await vi.advanceTimersByTimeAsync(ms);
        });
    };

    it("restarts the ceremony with a new challenge before the current one expires", async () => {
        renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        await advance(49000);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        await advance(1000);

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));
        expect(getOptionsMock).toHaveBeenCalledTimes(2);
        expect(getOptionsMock).toHaveBeenLastCalledWith(expect.anything(), true);
        expect(mocks.cancelCeremony).toHaveBeenCalledTimes(1);
    });

    it("keeps restarting the ceremony for as long as it is left waiting", async () => {
        renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        await advance(50000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));

        await advance(50000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(3));
    });

    it("ignores the result of a ceremony which has been restarted", async () => {
        let resolveFirst: (value: unknown) => void = () => {};

        getResultMock.mockReturnValueOnce(new Promise((r) => (resolveFirst = r)) as any);

        const { props } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        await advance(50000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));

        resolveFirst({ response: assertionResponse, result: AssertionResult.Success });

        await advance(0);

        expect(props.onAuthenticationStart).not.toHaveBeenCalled();
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("does not restart the ceremony once the user has picked a credential", async () => {
        getResultMock.mockResolvedValueOnce({ response: assertionResponse, result: AssertionResult.Success } as any);
        postResponseMock.mockReturnValue(pending());

        const { props } = renderForm();

        await waitFor(() => expect(props.onAuthenticationStart).toHaveBeenCalled());

        await advance(120000);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);
    });

    it("does not restart the ceremony while an explicit one is in progress", async () => {
        renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        fireEvent.click(getButton());

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));

        await advance(120000);

        expect(getOptionsMock).toHaveBeenCalledTimes(2);
        expect(getOptionsMock).toHaveBeenLastCalledWith(expect.anything(), false);
    });

    it("waits for the options request of the ceremony to settle before an explicit one starts", async () => {
        let resolveFirst: (value: unknown) => void = () => {};

        getOptionsMock.mockReturnValueOnce(new Promise((r) => (resolveFirst = r)) as any);

        renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        fireEvent.click(getButton());

        await advance(0);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        resolveFirst({ options: timedOptions, status: 200 });

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(2));
        expect(getOptionsMock).toHaveBeenLastCalledWith(expect.anything(), false);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));
        expect(getResultMock).toHaveBeenLastCalledWith(timedOptions, false);
    });

    it("waits for the options request of a superseded ceremony to settle before restarting", async () => {
        let resolveFirst: (value: unknown) => void = () => {};

        getOptionsMock.mockReturnValueOnce(new Promise((r) => (resolveFirst = r)) as any);

        renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        await act(async () => setVisibility("hidden"));
        await act(async () => setVisibility("visible"));

        await advance(0);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        resolveFirst({ options: timedOptions, status: 200 });

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(2));
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));
    });

    it("restarts the ceremony after an explicit one is cancelled by the user", async () => {
        getResultMock
            .mockReturnValueOnce(pending())
            .mockResolvedValueOnce({ result: AssertionResult.FailureUserConsent } as any);

        const { props } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationError).toHaveBeenCalled());

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(3));
        expect(getOptionsMock).toHaveBeenLastCalledWith(expect.anything(), true);
        expect(getResultMock).toHaveBeenLastCalledWith(timedOptions, true);
    });

    it("restarts the ceremony after the server rejects a credential picked from autofill", async () => {
        getResultMock.mockResolvedValueOnce({ response: assertionResponse, result: AssertionResult.Success } as any);
        postResponseMock.mockResolvedValue({ data: { status: "KO" }, status: 200 } as any);

        const { props } = renderForm();

        await waitFor(() => expect(props.onAuthenticationError).toHaveBeenCalled());

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));
        expect(props.onAuthenticationStop).toHaveBeenCalled();
        expect(getOptionsMock).toHaveBeenLastCalledWith(expect.anything(), true);
    });

    it("does not restart the ceremony after a successful sign in", async () => {
        getResultMock.mockResolvedValueOnce({ response: assertionResponse, result: AssertionResult.Success } as any);

        const { props } = renderForm();

        await waitFor(() => expect(props.onAuthenticationSuccess).toHaveBeenCalled());

        await advance(120000);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);
    });

    it("attempts the ceremony again later when the options request fails", async () => {
        getOptionsMock.mockResolvedValueOnce({ options: null, status: 500 } as any);

        const { props } = renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        await advance(1900);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        await advance(100);

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));
        expect(getOptionsMock).toHaveBeenCalledTimes(2);
        expect(props.onAuthenticationError).not.toHaveBeenCalled();
    });

    it("backs off exponentially while the options request keeps failing", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 500 } as any);

        renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        await advance(2000);
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(2));

        await advance(3900);
        expect(getOptionsMock).toHaveBeenCalledTimes(2);

        await advance(100);
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(3));

        await advance(7900);
        expect(getOptionsMock).toHaveBeenCalledTimes(3);

        await advance(100);
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(4));
    });

    it("caps the delay between attempts while the options request keeps failing", async () => {
        getOptionsMock.mockResolvedValue({ options: null, status: 500 } as any);

        renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        for (let delay = 2000; delay < 300000; delay *= 2) {
            const calls = getOptionsMock.mock.calls.length;

            await advance(delay);
            await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(calls + 1));
        }

        const calls = getOptionsMock.mock.calls.length;

        await advance(300000);
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(calls + 1));

        await advance(300000);
        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(calls + 2));
    });

    it("attempts the ceremony again shortly when the browser rejects it without a credential", async () => {
        getResultMock.mockResolvedValueOnce({ result: AssertionResult.FailureUserConsent } as any);

        const { props } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        await advance(1900);

        expect(getResultMock).toHaveBeenCalledTimes(1);

        await advance(100);

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));
        expect(getResultMock).toHaveBeenLastCalledWith(timedOptions, true);
        expect(props.onAuthenticationError).not.toHaveBeenCalled();
    });

    it("resets the back off once a ceremony has been left waiting until it is restarted", async () => {
        getResultMock
            .mockResolvedValueOnce({ result: AssertionResult.FailureUserConsent } as any)
            .mockResolvedValueOnce({ result: AssertionResult.FailureUserConsent } as any)
            .mockReturnValueOnce(pending())
            .mockResolvedValueOnce({ result: AssertionResult.FailureUserConsent } as any);

        renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        await advance(2000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));

        await advance(4000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(3));

        await advance(50000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(4));

        await advance(2000);
        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(5));
    });

    it("attempts the ceremony again later when the options request throws", async () => {
        getOptionsMock.mockRejectedValueOnce(new Error("boom"));

        const { props } = renderForm();

        await waitFor(() => expect(getOptionsMock).toHaveBeenCalledTimes(1));

        await advance(2000);

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));
        expect(props.onAuthenticationError).not.toHaveBeenCalled();
    });

    it("stops restarting the ceremony when the component unmounts", async () => {
        const { unmount } = renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        unmount();

        await advance(120000);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);
        expect((getOptionsMock.mock.calls[0][0] as AbortSignal).aborted).toBe(true);
    });
});

describe("conditional mediation visibility", () => {
    const timedOptions = { challenge: "challenge", timeout: 60000 } as any;

    beforeEach(() => {
        mocks.autofillSupported = true;
        vi.useFakeTimers({ shouldAdvanceTime: true });
        getOptionsMock.mockResolvedValue({ options: timedOptions, status: 200 } as any);
        getResultMock.mockReturnValue(pending());
    });

    const advance = async (ms: number) => {
        await act(async () => {
            await vi.advanceTimersByTimeAsync(ms);
        });
    };

    it("does not start a ceremony while the page is hidden", async () => {
        setVisibility("hidden", false);

        renderForm();

        await advance(120000);

        expect(getOptionsMock).not.toHaveBeenCalled();
    });

    it("starts a ceremony once a hidden page becomes visible", async () => {
        setVisibility("hidden", false);

        renderForm();

        await advance(0);

        expect(getOptionsMock).not.toHaveBeenCalled();

        await act(async () => setVisibility("visible"));

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));
        expect(getOptionsMock).toHaveBeenLastCalledWith(expect.anything(), true);
    });

    it("cancels the ceremony and stops restarting it while the page is hidden", async () => {
        renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        await act(async () => setVisibility("hidden"));

        expect(mocks.cancelCeremony).toHaveBeenCalledTimes(1);

        await advance(120000);

        expect(getOptionsMock).toHaveBeenCalledTimes(1);

        await act(async () => setVisibility("visible"));

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));
    });

    it("does not cancel an explicit ceremony when the page is hidden", async () => {
        renderForm();

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(1));

        fireEvent.click(getButton());

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));

        mocks.cancelCeremony.mockClear();

        await act(async () => setVisibility("hidden"));

        expect(mocks.cancelCeremony).not.toHaveBeenCalled();
    });

    it("does not abort the sign in when the page is hidden after a credential is picked from autofill", async () => {
        getResultMock.mockResolvedValueOnce({ response: assertionResponse, result: AssertionResult.Success } as any);

        const { props } = renderForm({ rememberMe: true });

        await waitFor(() => expect(getRememberMeDialog()).toBeInTheDocument());

        await act(async () => setVisibility("hidden"));

        await answerRememberMe(true);

        await waitFor(() => expect(props.onAuthenticationSuccess).toHaveBeenCalled());
        expect(postResponseMock.mock.calls[0][1]).toBe(true);
        expect((postResponseMock.mock.calls[0][7] as AbortSignal | undefined)?.aborted).not.toBe(true);
    });
});

describe("remember me", () => {
    it("does not prompt and never remembers when the feature is disabled", async () => {
        const { props } = renderForm({ rememberMe: false });

        fireEvent.click(getButton());

        await waitFor(() => expect(postResponseMock).toHaveBeenCalled());

        expect(getRememberMeDialog()).not.toBeInTheDocument();
        expect(postResponseMock.mock.calls[0][1]).toBe(false);
        expect(props.onAuthenticationSuccess).toHaveBeenCalled();
    });

    it("prompts only after the assertion has produced a credential", async () => {
        let resolve: (value: unknown) => void = () => {};
        getResultMock.mockReturnValue(new Promise((r) => (resolve = r)) as any);

        renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await waitFor(() => expect(getResultMock).toHaveBeenCalled());

        expect(getRememberMeDialog()).not.toBeInTheDocument();

        resolve({ response: assertionResponse, result: AssertionResult.Success });

        await waitFor(() => expect(getRememberMeDialog()).toBeInTheDocument());
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("remembers the session when the user answers yes", async () => {
        renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await answerRememberMe(true);

        await waitFor(() => expect(postResponseMock).toHaveBeenCalled());
        expect(postResponseMock.mock.calls[0][1]).toBe(true);
    });

    it("does not remember the session when the user answers no", async () => {
        renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await answerRememberMe(false);

        await waitFor(() => expect(postResponseMock).toHaveBeenCalled());
        expect(postResponseMock.mock.calls[0][1]).toBe(false);
    });

    it("cancels the sign in when the prompt is dismissed", async () => {
        const { props } = renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await waitFor(() => expect(getRememberMeDialog()).toBeInTheDocument());

        fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });

        await waitFor(() => expect(getRememberMeDialog()).not.toBeInTheDocument());
        await waitFor(() => expect(props.onAuthenticationStop).toHaveBeenCalled());
        expect(postResponseMock).not.toHaveBeenCalled();
        expect(props.onAuthenticationError).not.toHaveBeenCalled();
        expect(props.onAuthenticationSuccess).not.toHaveBeenCalled();
        expect(getButton()).not.toBeDisabled();
    });

    it("restarts the conditional ceremony when the prompt is dismissed", async () => {
        mocks.autofillSupported = true;
        getResultMock
            .mockResolvedValueOnce({ response: assertionResponse, result: AssertionResult.Success } as any)
            .mockReturnValue(pending());

        renderForm({ rememberMe: true });

        await waitFor(() => expect(getRememberMeDialog()).toBeInTheDocument());

        fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });

        await waitFor(() => expect(getResultMock).toHaveBeenCalledTimes(2));
        expect(getResultMock).toHaveBeenLastCalledWith(options, true);
        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("does not sign in when the component unmounts while prompting", async () => {
        const { unmount } = renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await waitFor(() => expect(getRememberMeDialog()).toBeInTheDocument());

        unmount();

        await act(async () => {});

        expect(postResponseMock).not.toHaveBeenCalled();
    });

    it("closes the prompt once it has been answered", async () => {
        renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await answerRememberMe(true);

        await waitFor(() => expect(getRememberMeDialog()).not.toBeInTheDocument());
    });

    it("does not prompt when the ceremony fails before producing a credential", async () => {
        getResultMock.mockResolvedValue({ result: AssertionResult.FailureUserConsent } as any);

        const { props } = renderForm({ rememberMe: true });

        fireEvent.click(getButton());

        await waitFor(() => expect(props.onAuthenticationError).toHaveBeenCalled());

        expect(getRememberMeDialog()).not.toBeInTheDocument();
        expect(postResponseMock).not.toHaveBeenCalled();
    });
});
