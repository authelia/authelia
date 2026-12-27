// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Get } from "@services/Client";
import { getUserWebAuthnCredentials } from "@services/UserWebAuthnCredentials";

vi.mock("@services/Api", () => ({
    WebAuthnCredentialsPath: "/webauthn/credentials",
}));
vi.mock("@services/Client", () => ({
    Get: vi.fn(),
}));

it("returns credentials when present", async () => {
    const creds = [{ description: "key", id: "1" }];
    (Get as any).mockResolvedValue(creds);
    const result = await getUserWebAuthnCredentials();
    expect(Get).toHaveBeenCalledWith("/webauthn/credentials");
    expect(result).toEqual(creds);
});

it("returns empty array when there are none", async () => {
    (Get as any).mockResolvedValue([]);
    const result = await getUserWebAuthnCredentials();
    expect(result).toEqual([]);
});
