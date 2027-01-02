// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import {
    getDuoSelfEnrollment,
    getEmbeddedVariable,
    getExternalIdentityLogin,
    getFederationLogin,
    getFederationUpstreamHost,
    getLogoOverride,
    getLogoutConfirm,
    getPasskeyLogin,
    getPrivacyPolicyEnabled,
    getPrivacyPolicyRequireAccept,
    getPrivacyPolicyURL,
    getRegistrationURL,
    getRememberMe,
    getResetPassword,
    getResetPasswordCustomURL,
    getTOTPAppAppleStore,
    getTOTPAppGooglePlay,
    getTheme,
} from "@utils/Configuration";

beforeEach(() => {
    document.body.getAttributeNames().forEach((attr) => {
        document.body.removeAttribute(attr);
    });
});

it("returns the embedded variable value", () => {
    document.body.dataset.testvar = "hello";
    expect(getEmbeddedVariable("testvar")).toBe("hello");
});

it("throws when the embedded variable is missing", () => {
    expect(() => getEmbeddedVariable("missing")).toThrow("No missing embedded variable detected");
});

it("returns true when duo self enrollment is enabled", () => {
    document.body.dataset.duoselfenrollment = "true";
    expect(getDuoSelfEnrollment()).toBe(true);
});

it("returns false when duo self enrollment is not true", () => {
    document.body.dataset.duoselfenrollment = "false";
    expect(getDuoSelfEnrollment()).toBe(false);
});

it("returns true when logo override is enabled", () => {
    document.body.dataset.logooverride = "true";
    expect(getLogoOverride()).toBe(true);
});

it("returns false when logo override is not true", () => {
    document.body.dataset.logooverride = "false";
    expect(getLogoOverride()).toBe(false);
});

it.each([
    ["true", true],
    ["false", false],
])("returns whether a logout must be confirmed when it's %s", (value, expected) => {
    document.body.dataset.logoutconfirm = value;
    expect(getLogoutConfirm()).toBe(expected);
});

it("returns true when remember me is enabled", () => {
    document.body.dataset.rememberme = "true";
    expect(getRememberMe()).toBe(true);
});

it("returns true when reset password is enabled", () => {
    document.body.dataset.resetpassword = "true";
    expect(getResetPassword()).toBe(true);
});

it("returns true when passkey login is enabled", () => {
    document.body.dataset.passkeylogin = "true";
    expect(getPasskeyLogin()).toBe(true);
});

it("returns true when openid connect login is enabled", () => {
    document.body.dataset.externalidentitylogin = "true";
    expect(getExternalIdentityLogin()).toBe(true);
});

it("returns false when openid connect login is not true", () => {
    document.body.dataset.externalidentitylogin = "false";
    expect(getExternalIdentityLogin()).toBe(false);
});

it("returns federation login settings", () => {
    document.body.dataset.federationlogin = "true";
    document.body.dataset.federationupstreamhost = "auth.example.com";
    expect(getFederationLogin()).toBe(true);
    expect(getFederationUpstreamHost()).toBe("auth.example.com");

    document.body.dataset.federationlogin = "false";
    document.body.dataset.federationupstreamhost = "";
    expect(getFederationLogin()).toBe(false);
    expect(getFederationUpstreamHost()).toBe("");
});

it("returns the reset password custom URL", () => {
    document.body.dataset.resetpasswordcustomurl = "https://example.com";
    expect(getResetPasswordCustomURL()).toBe("https://example.com");

    document.body.dataset.totpappapplestore = "https://apps.example.com/app/id1";
    expect(getTOTPAppAppleStore()).toBe("https://apps.example.com/app/id1");

    document.body.dataset.totpappgoogleplay = "https://play.example.com/store/apps/details?id=org.example.otp";
    expect(getTOTPAppGooglePlay()).toBe("https://play.example.com/store/apps/details?id=org.example.otp");
});

it("returns the registration URL", () => {
    document.body.dataset.registrationurl = "https://register.example.com";
    expect(getRegistrationURL()).toBe("https://register.example.com");
});

it("returns true when privacy policy URL is not empty", () => {
    document.body.dataset.privacypolicyurl = "https://example.com/privacy";
    expect(getPrivacyPolicyEnabled()).toBe(true);
});

it("returns false when privacy policy URL is empty", () => {
    document.body.dataset.privacypolicyurl = "";
    expect(getPrivacyPolicyEnabled()).toBe(false);
});

it("returns the privacy policy URL", () => {
    document.body.dataset.privacypolicyurl = "https://example.com/privacy";
    expect(getPrivacyPolicyURL()).toBe("https://example.com/privacy");
});

it("returns true when privacy policy accept is required", () => {
    document.body.dataset.privacypolicyaccept = "true";
    expect(getPrivacyPolicyRequireAccept()).toBe(true);
});

it("returns the theme value", () => {
    document.body.dataset.theme = "dark";
    expect(getTheme()).toBe("dark");
});
