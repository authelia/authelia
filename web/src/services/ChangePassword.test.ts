// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { postPasswordChange, postPasswordChangeLogoutEverywhere } from "@services/ChangePassword";
import { PostWithWarning } from "@services/Client";

vi.mock("@services/Api", () => ({
    ChangePasswordPath: "/change-password",
}));

vi.mock("@services/Client", () => ({
    PostWithWarning: vi.fn(),
}));

it("changes the password and returns the warning", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "password_change_logout_incomplete" });

    await expect(postPasswordChange("user", "old", "new")).resolves.toEqual({
        warning: "password_change_logout_incomplete",
    });

    expect(PostWithWarning).toHaveBeenCalledWith("/change-password", {
        new_password: "new",
        old_password: "old",
        username: "user",
    });
});

it("requests a logout everywhere and returns the warning", async () => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "password_change_logout_incomplete" });

    await expect(postPasswordChangeLogoutEverywhere("user", "old", "new")).resolves.toEqual({
        warning: "password_change_logout_incomplete",
    });

    expect(PostWithWarning).toHaveBeenCalledWith("/change-password", {
        logout_everywhere: true,
        new_password: "new",
        old_password: "old",
        username: "user",
    });
});
