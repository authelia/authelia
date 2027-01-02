// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

export function getEmbeddedVariable(variableName: string) {
    const value = document.body.getAttribute(`data-${variableName}`);
    if (value === null) {
        throw new Error(`No ${variableName} embedded variable detected`);
    }

    return value;
}

export function getCSPNonce() {
    return document.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')?.content ?? "";
}

export function getCSRFCookieName() {
    return getEmbeddedVariable("csrfcookiename");
}

export function getDuoSelfEnrollment() {
    return getEmbeddedVariable("duoselfenrollment") === "true";
}

export function getLogoOverride() {
    return getEmbeddedVariable("logooverride") === "true";
}

export function getLogoutConfirm() {
    return getEmbeddedVariable("logoutconfirm") === "true";
}

export function getRememberMe() {
    return getEmbeddedVariable("rememberme") === "true";
}

export function getResetPassword() {
    return getEmbeddedVariable("resetpassword") === "true";
}

export function getPasskeyLogin() {
    return getEmbeddedVariable("passkeylogin") === "true";
}

export function getExternalIdentityLogin() {
    return getEmbeddedVariable("externalidentitylogin") === "true";
}

export function getFederationLogin() {
    return getEmbeddedVariable("federationlogin") === "true";
}

export function getFederationUpstreamHost() {
    return getEmbeddedVariable("federationupstreamhost");
}

export function getResetPasswordCustomURL() {
    return getEmbeddedVariable("resetpasswordcustomurl");
}

export function getTOTPAppAppleStore() {
    return getEmbeddedVariable("totpappapplestore");
}

export function getTOTPAppGooglePlay() {
    return getEmbeddedVariable("totpappgoogleplay");
}

export function getRegistrationURL() {
    return getEmbeddedVariable("registrationurl");
}

export function getPrivacyPolicyEnabled() {
    return getEmbeddedVariable("privacypolicyurl") !== "";
}

export function getPrivacyPolicyURL() {
    return getEmbeddedVariable("privacypolicyurl");
}

export function getPrivacyPolicyRequireAccept() {
    return getEmbeddedVariable("privacypolicyaccept") === "true";
}

export function getTheme() {
    return getEmbeddedVariable("theme");
}
