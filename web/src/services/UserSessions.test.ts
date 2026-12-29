// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { PostWithWarning } from "@services/Client";
import { postUserSessionsLogout } from "@services/UserSessions";

vi.mock("@services/Api", () => ({
    UserSessionsLogoutPath: "/user/sessions/logout",
}));

vi.mock("@services/Client", () => ({
    PostWithWarning: vi.fn(),
}));

it.each([true, false])("requests the logout with everywhere set to %s and returns the warning", async (everywhere) => {
    vi.mocked(PostWithWarning).mockResolvedValue({ warning: "user_sessions_logout_incomplete" });

    await expect(postUserSessionsLogout(everywhere)).resolves.toEqual({ warning: "user_sessions_logout_incomplete" });

    expect(PostWithWarning).toHaveBeenCalledWith("/user/sessions/logout", { logout_everywhere: everywhere });
});
