// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { UserSessionsLogoutPath } from "@services/Api";
import { PostWithWarning } from "@services/Client";

interface PostUserSessionsLogout {
    logout_everywhere: boolean;
}

export async function postUserSessionsLogout(logoutEverywhere: boolean) {
    const data: PostUserSessionsLogout = { logout_everywhere: logoutEverywhere };

    return PostWithWarning(UserSessionsLogoutPath, data);
}
