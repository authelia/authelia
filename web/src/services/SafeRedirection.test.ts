// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { PostWithOptionalResponse } from "@services/Client";
import { checkSafeRedirection, isRequiredLevelMet } from "@services/SafeRedirection";
import { AuthenticationLevel } from "@services/State";

vi.mock("@services/Api", () => ({
    ChecksSafeRedirectionPath: "/checks/safe-redirection",
}));
vi.mock("@services/Client", () => ({
    PostWithOptionalResponse: vi.fn(),
}));

it("posts uri for safe redirection check", async () => {
    (PostWithOptionalResponse as any).mockResolvedValue({ ok: true });
    const result = await checkSafeRedirection("https://example.com");
    expect(PostWithOptionalResponse).toHaveBeenCalledWith("/checks/safe-redirection", {
        uri: "https://example.com",
    });
    expect(result).toEqual({ ok: true });
});

it.each([
    ["bypass", AuthenticationLevel.Unauthenticated, true],
    ["one_factor", AuthenticationLevel.Unauthenticated, false],
    ["one_factor", AuthenticationLevel.OneFactor, true],
    ["one_factor", AuthenticationLevel.TwoFactor, true],
    ["two_factor", AuthenticationLevel.OneFactor, false],
    ["two_factor", AuthenticationLevel.TwoFactor, true],
    ["deny", AuthenticationLevel.TwoFactor, false],
    [undefined, AuthenticationLevel.TwoFactor, false],
] as const)("required level %s is met at authentication level %d: %s", (required, level, expected) => {
    expect(isRequiredLevelMet(required, level)).toBe(expected);
});
