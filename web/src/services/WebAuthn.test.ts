// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    WebAuthnAbortService,
    browserSupportsWebAuthn,
    startAuthentication,
    startRegistration,
} from "@simplewebauthn/browser";
import axios from "axios";

import { AssertionResult, AttestationResult } from "@models/WebAuthn";
import { validateStatusAuthentication } from "@services/Api";
import {
    cancelWebAuthnCeremony,
    deleteUserWebAuthnCredential,
    finishWebAuthnRegistration,
    getWebAuthnOptions,
    getWebAuthnPasskeyOptions,
    getWebAuthnRegistrationOptions,
    getWebAuthnResult,
    isWebAuthnSupported,
    postWebAuthnPasskeyResponse,
    postWebAuthnResponse,
    startWebAuthnRegistration,
    updateUserWebAuthnCredential,
} from "@services/WebAuthn";

vi.mock("axios", async () => {
    const actual = await vi.importActual<typeof import("axios")>("axios");
    const mocked = vi.fn() as any;
    mocked.get = vi.fn();
    mocked.post = vi.fn();
    mocked.put = vi.fn();
    return { ...actual, default: mocked };
});
vi.mock("@simplewebauthn/browser", () => ({
    browserSupportsWebAuthn: vi.fn(),
    startAuthentication: vi.fn(),
    startRegistration: vi.fn(),
    WebAuthnAbortService: { cancelCeremony: vi.fn() },
}));
beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => {});
});

vi.mock("@services/Api", () => ({
    FirstFactorPasskeyConditionalPath: "/firstfactor/passkey/conditional",
    FirstFactorPasskeyPath: "/firstfactor/passkey",
    validateStatusAuthentication: vi.fn(),
    validateStatusWebAuthnCreation: vi.fn(),
    WebAuthnAssertionPath: "/webauthn/assertion",
    WebAuthnCredentialPath: "/webauthn/credential",
    WebAuthnRegistrationPath: "/webauthn/registration",
}));

it("handles successful webauthn options", async () => {
    const mockRes = { data: { data: { publicKey: "options" }, status: "OK" }, status: 200 };
    (axios.get as any).mockResolvedValue(mockRes);

    const result = await getWebAuthnOptions();
    expect(result).toEqual({ options: "options", status: 200 });
});

it("handles webauthn options with no data", async () => {
    const mockRes = { data: { status: "KO" }, status: 400 };
    (axios.get as any).mockResolvedValue(mockRes);

    const result = await getWebAuthnOptions();
    expect(result).toEqual({ status: 400 });
});

it("handles successful webauthn result", async () => {
    (startAuthentication as any).mockResolvedValue("response");

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.Success);
    expect(startAuthentication).toHaveBeenLastCalledWith({ optionsJSON: {}, useBrowserAutofill: false });
    expect(result.response).toBe("response");
});

it("handles webauthn result with AbortError dom exception", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "AbortError"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureAborted);
});

it("handles webauthn result with NotAllowedError dom exception", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "NotAllowedError"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureUserConsent);
});

it("does not log a webauthn result which was aborted", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "AbortError"));

    await getWebAuthnResult({} as any, true);

    expect(console.error).not.toHaveBeenCalled();
});

it("does not log a webauthn result which was cancelled by the abort service", async () => {
    const error = Object.assign(new Error("cancelled"), { code: "ERROR_CEREMONY_ABORTED", name: "AbortError" });

    (startAuthentication as any).mockRejectedValue(error);

    const result = await getWebAuthnResult({} as any, true);

    expect(result.result).toBe(AssertionResult.FailureAborted);
    expect(console.error).not.toHaveBeenCalled();
});

it("logs a webauthn result which was not allowed", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "NotAllowedError"));

    await getWebAuthnResult({} as any);

    expect(console.error).toHaveBeenCalled();
});

it("handles webauthn result with a passthrough NotAllowedError from the library", async () => {
    const { WebAuthnError } =
        await vi.importActual<typeof import("@simplewebauthn/browser")>("@simplewebauthn/browser");
    (startAuthentication as any).mockRejectedValue(
        new WebAuthnError({
            cause: new DOMException("timed out", "NotAllowedError"),
            code: "ERROR_PASSTHROUGH_SEE_CAUSE_PROPERTY",
            message: "timed out",
        }),
    );

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureUserConsent);
});

it("handles webauthn result with an aborted ceremony from the library", async () => {
    const { WebAuthnError } =
        await vi.importActual<typeof import("@simplewebauthn/browser")>("@simplewebauthn/browser");
    (startAuthentication as any).mockRejectedValue(
        new WebAuthnError({
            cause: new DOMException("aborted", "AbortError"),
            code: "ERROR_CEREMONY_ABORTED",
            message: "Authentication ceremony was sent an abort signal",
        }),
    );

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureAborted);
});

it("handles webauthn result with an authenticator error from the library", async () => {
    const { WebAuthnError } =
        await vi.importActual<typeof import("@simplewebauthn/browser")>("@simplewebauthn/browser");
    (startAuthentication as any).mockRejectedValue(
        new WebAuthnError({
            cause: new DOMException("failed", "UnknownError"),
            code: "ERROR_AUTHENTICATOR_GENERAL_ERROR",
            message: "The authenticator was unable to process the specified options",
        }),
    );

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureSyntax);
});

it("handles webauthn result when the browser does not support webauthn", async () => {
    (startAuthentication as any).mockRejectedValue(new Error("WebAuthn is not supported in this browser"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureUnknown);
});

it("reports browser support for webauthn", () => {
    (browserSupportsWebAuthn as any).mockReturnValue(false);

    expect(isWebAuthnSupported()).toBe(false);
});

it("cancels the active webauthn ceremony", () => {
    cancelWebAuthnCeremony();

    expect(WebAuthnAbortService.cancelCeremony).toHaveBeenCalled();
});

it("handles webauthn result with UnknownError dom exception", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "UnknownError"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureSyntax);
});

it("handles webauthn result with InvalidStateError dom exception", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "InvalidStateError"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureUnrecognized);
});

it("handles webauthn result with SecurityError and appid extension", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "SecurityError"));

    const result = await getWebAuthnResult({ extensions: { appid: "test" } } as any);
    expect(result.result).toBe(AssertionResult.FailureU2FFacetID);
});

it("handles webauthn result with SecurityError without appid extension", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "SecurityError"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureUnknownSecurity);
});

it("handles webauthn result with unhandled dom exception", async () => {
    (startAuthentication as any).mockRejectedValue(new DOMException("test", "DataError"));

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.FailureUnknown);
});

it("handles webauthn result with null response", async () => {
    (startAuthentication as any).mockResolvedValue(null);

    const result = await getWebAuthnResult({} as any);
    expect(result.result).toBe(AssertionResult.Failure);
});

it("handles webauthn response posting", async () => {
    (axios.post as any).mockResolvedValue("response");

    const result = await postWebAuthnResponse("authResponse" as any, "url", "flow", "flowtype", "sub", "code");
    expect(axios.post).toHaveBeenCalledWith(
        "/webauthn/assertion",
        {
            flow: "flowtype",
            flowID: "flow",
            response: "authResponse",
            subflow: "sub",
            targetURL: "url",
            userCode: "code",
        },
        { signal: undefined, validateStatus: validateStatusAuthentication },
    );
    expect(result).toBe("response");
});

it("handles successful webauthn passkey options", async () => {
    const mockRes = { data: { data: { publicKey: "options" }, status: "OK" }, status: 200 };
    (axios.get as any).mockResolvedValue(mockRes);

    const result = await getWebAuthnPasskeyOptions();
    expect(result).toEqual({ options: "options", status: 200 });
});

it("requests browser autofill for a conditionally mediated webauthn result", async () => {
    (startAuthentication as any).mockResolvedValue("response");

    const result = await getWebAuthnResult({} as any, true);
    expect(result.result).toBe(AssertionResult.Success);
    expect(startAuthentication).toHaveBeenLastCalledWith({ optionsJSON: {}, useBrowserAutofill: true });
});

it("handles webauthn passkey options with no data", async () => {
    const mockRes = { data: { status: "KO" }, status: 400 };
    (axios.get as any).mockResolvedValue(mockRes);

    const result = await getWebAuthnPasskeyOptions();
    expect(result).toEqual({ status: 400 });
});

it("handles webauthn passkey response posting", async () => {
    (axios.post as any).mockResolvedValue("response");

    const result = await postWebAuthnPasskeyResponse(
        "authResponse" as any,
        true,
        "url",
        "POST",
        "flow",
        "flowtype",
        "sub",
    );
    expect(axios.post).toHaveBeenCalledWith(
        "/firstfactor/passkey",
        {
            flow: "flowtype",
            flowID: "flow",
            keepMeLoggedIn: true,
            requestMethod: "POST",
            response: "authResponse",
            subflow: "sub",
            targetURL: "url",
        },
        { signal: undefined, validateStatus: validateStatusAuthentication },
    );
    expect(result).toBe("response");
});

it("handles successful webauthn registration options", async () => {
    const mockRes = { data: { data: { publicKey: "options" }, status: "OK" }, status: 200 };
    (axios.put as any).mockResolvedValue(mockRes);

    const result = await getWebAuthnRegistrationOptions("desc");
    expect(axios.put).toHaveBeenCalledWith(
        "/webauthn/registration",
        { description: "desc" },
        { validateStatus: expect.any(Function) },
    );
    expect(result).toEqual({ options: "options", status: 200 });
});

it("handles webauthn registration options with no data", async () => {
    const mockRes = { data: { status: "KO" }, status: 400 };
    (axios.put as any).mockResolvedValue(mockRes);

    const result = await getWebAuthnRegistrationOptions("desc");
    expect(result).toEqual({ status: 400 });
});

it("handles successful webauthn registration start", async () => {
    (startRegistration as any).mockResolvedValue("response");

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.Success);
    expect(result.response).toBe("response");
});

it("handles webauthn registration start with AbortError dom exception", async () => {
    (startRegistration as any).mockRejectedValue(new DOMException("test", "AbortError"));

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.FailureUserConsent);
});

it("handles webauthn registration start with UnknownError dom exception", async () => {
    (startRegistration as any).mockRejectedValue(new DOMException("test", "UnknownError"));

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.FailureSyntax);
});

it("handles webauthn registration start with NotSupportedError dom exception", async () => {
    (startRegistration as any).mockRejectedValue(new DOMException("test", "NotSupportedError"));

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.FailureSupport);
});

it("handles webauthn registration start with InvalidStateError dom exception", async () => {
    (startRegistration as any).mockRejectedValue(new DOMException("test", "InvalidStateError"));

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.FailureExcluded);
});

it("handles webauthn registration start with ConstraintError dom exception", async () => {
    (startRegistration as any).mockRejectedValue(new DOMException("test", "ConstraintError"));

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.FailureUserVerificationOrResidentKey);
});

it("handles webauthn registration start with unhandled dom exception", async () => {
    (startRegistration as any).mockRejectedValue(new DOMException("test", "DataError"));

    const result = await startWebAuthnRegistration({} as any);
    expect(result.result).toBe(AttestationResult.FailureUnknown);
});

it("handles successful webauthn registration finish", async () => {
    const mockRes = { data: { status: "OK" }, status: 200 };
    (axios.post as any).mockResolvedValue(mockRes);

    const result = await finishWebAuthnRegistration({} as any);
    expect(result).toEqual({ status: AttestationResult.Success });
});

it("handles webauthn registration finish with error", async () => {
    const mockError = { response: {} };
    (axios.post as any).mockRejectedValue(mockError);

    const result = await finishWebAuthnRegistration({} as any);
    expect(result).toEqual({ status: AttestationResult.Failure });
});

it("handles webauthn registration finish with axios error code", async () => {
    const { AxiosError } = await import("axios");
    const axiosError = new AxiosError("fail", undefined, undefined, undefined, {
        data: { code: "webauthn_register_failed", message: "Unable to register your security key.", status: "KO" },
    } as any);
    (axios.post as any).mockRejectedValue(axiosError);

    const result = await finishWebAuthnRegistration({} as any);
    expect(result).toEqual({ code: "webauthn_register_failed", status: AttestationResult.Failure });
});

it("handles webauthn registration finish with a ko body", async () => {
    (axios.post as any).mockResolvedValue({ data: { code: "operation_failed", status: "KO" }, status: 200 });

    const result = await finishWebAuthnRegistration({} as any);
    expect(result).toEqual({ code: "operation_failed", status: AttestationResult.Failure });
});

it("forwards the abort signal through GET, assertion POST and passkey POST", async () => {
    const signal = new AbortController().signal;
    const mockRes = { data: { data: { publicKey: "options" }, status: "OK" }, status: 200 };
    (axios.get as any).mockResolvedValue(mockRes);
    (axios.post as any).mockResolvedValue("response");

    await getWebAuthnOptions(signal);
    expect(axios.get).toHaveBeenLastCalledWith("/webauthn/assertion", {
        signal,
        validateStatus: validateStatusAuthentication,
    });

    await getWebAuthnPasskeyOptions(signal);
    expect(axios.get).toHaveBeenLastCalledWith("/firstfactor/passkey", {
        signal,
        validateStatus: validateStatusAuthentication,
    });

    await getWebAuthnPasskeyOptions(signal, true);
    expect(axios.get).toHaveBeenLastCalledWith("/firstfactor/passkey/conditional", {
        signal,
        validateStatus: validateStatusAuthentication,
    });

    await postWebAuthnResponse("authResponse" as any, "url", "flow", "flowtype", "sub", "code", signal);
    expect(axios.post).toHaveBeenLastCalledWith("/webauthn/assertion", expect.any(Object), {
        signal,
        validateStatus: validateStatusAuthentication,
    });

    await postWebAuthnPasskeyResponse("authResponse" as any, true, "url", "POST", "flow", "flowtype", "sub", signal);
    expect(axios.post).toHaveBeenLastCalledWith("/firstfactor/passkey", expect.any(Object), {
        signal,
        validateStatus: validateStatusAuthentication,
    });
});

it("handles webauthn credential deletion", async () => {
    (axios as any).mockResolvedValue("response");

    const result = await deleteUserWebAuthnCredential("cred123");
    expect(axios).toHaveBeenCalledWith({
        method: "DELETE",
        url: "/webauthn/credential/cred123",
        validateStatus: expect.any(Function),
    });
    expect(result).toBe("response");
});

it("handles webauthn credential update", async () => {
    (axios as any).mockResolvedValue("response");

    const result = await updateUserWebAuthnCredential("cred123", "desc");
    expect(axios).toHaveBeenCalledWith({
        data: { description: "desc" },
        method: "PUT",
        url: "/webauthn/credential/cred123",
        validateStatus: expect.any(Function),
    });
    expect(result).toBe("response");
});
