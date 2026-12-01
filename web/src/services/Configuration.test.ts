// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { SecondFactorMethod } from "@models/Methods";
import { Get } from "@services/Client";
import { getConfiguration } from "@services/Configuration";
import { toSecondFactorMethod } from "@services/UserInfo";

vi.mock("@services/Api", () => ({
    ConfigurationPath: "/configuration",
}));
vi.mock("@services/Client", () => ({
    Get: vi.fn(),
}));
vi.mock("@services/UserInfo", () => ({
    toSecondFactorMethod: vi.fn((m: string) => m),
}));

it("gets configuration and transforms available methods", async () => {
    (Get as any).mockResolvedValue({
        available_methods: ["totp", "webauthn"],
        password_change_disabled: false,
        password_reset_disabled: true,
        recovery_codes_disabled: true,
    });
    (toSecondFactorMethod as any).mockImplementation((m: string) =>
        m === "totp" ? SecondFactorMethod.TOTP : SecondFactorMethod.WebAuthn,
    );

    const result = await getConfiguration();
    expect(Get).toHaveBeenCalledWith("/configuration");
    expect(result.available_methods).toBeInstanceOf(Set);
    expect(result.available_methods.has(SecondFactorMethod.TOTP)).toBe(true);
    expect(result.available_methods.has(SecondFactorMethod.WebAuthn)).toBe(true);
    expect(result.password_change_disabled).toBe(false);
    expect(result.password_reset_disabled).toBe(true);
});

it("defaults the mobile credential registration to false", async () => {
    (Get as any).mockResolvedValue({
        available_methods: [],
        password_change_disabled: false,
        password_reset_disabled: false,
    });

    const result = await getConfiguration();
    expect(result.mobile_credential_registration).toBe(false);
});

it("passes the mobile credential registration through", async () => {
    (Get as any).mockResolvedValue({
        available_methods: [],
        mobile_credential_registration: true,
        password_change_disabled: false,
        password_reset_disabled: false,
    });

    const result = await getConfiguration();
    expect(result.mobile_credential_registration).toBe(true);
});

it("defaults the mobile credential to enabled when the method is available", async () => {
    (toSecondFactorMethod as any).mockImplementation((m: string) =>
        m === "mobile_app" ? SecondFactorMethod.MobileApp : SecondFactorMethod.TOTP,
    );
    (Get as any).mockResolvedValue({
        available_methods: ["mobile_app"],
        password_change_disabled: false,
        password_reset_disabled: false,
    });

    const result = await getConfiguration();
    expect(result.mobile_credential_enabled).toBe(true);
});

it("passes the mobile credential enabled flag through while sign in is off", async () => {
    (toSecondFactorMethod as any).mockImplementation((m: string) =>
        m === "mobile_app" ? SecondFactorMethod.MobileApp : SecondFactorMethod.TOTP,
    );
    (Get as any).mockResolvedValue({
        available_methods: ["totp"],
        mobile_credential_enabled: true,
        password_change_disabled: false,
        password_reset_disabled: false,
    });

    const result = await getConfiguration();
    expect(result.mobile_credential_enabled).toBe(true);
    expect(result.available_methods.has(SecondFactorMethod.MobileApp)).toBe(false);
});

it("defaults the mobile credential nonce modes to the number mode", async () => {
    (Get as any).mockResolvedValue({
        available_methods: [],
        password_change_disabled: false,
        password_reset_disabled: false,
    });

    const result = await getConfiguration();
    expect(result.mobile_credential_nonce_modes).toEqual(["number"]);
});

it("passes the mobile credential nonce modes through", async () => {
    (Get as any).mockResolvedValue({
        available_methods: [],
        mobile_credential_nonce_modes: ["number", "pictures"],
        password_change_disabled: false,
        password_reset_disabled: false,
    });

    const result = await getConfiguration();
    expect(result.mobile_credential_nonce_modes).toEqual(["number", "pictures"]);
});
