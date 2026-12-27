// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ChangePasswordPath } from "@services/Api";
import { PostWithOptionalResponse, PostWithWarning } from "@services/Client";

interface PostPasswordChange {
    username: string;
    old_password: string;
    new_password: string;
    logout_everywhere?: boolean;
}

export async function postPasswordChange(username: string, old_password: string, new_password: string) {
    const data: PostPasswordChange = {
        new_password,
        old_password,
        username,
    };
    return PostWithOptionalResponse(ChangePasswordPath, data);
}

export async function postPasswordChangeLogoutEverywhere(username: string, old_password: string, new_password: string) {
    const data: PostPasswordChange = {
        logout_everywhere: true,
        new_password,
        old_password,
        username,
    };
    return PostWithWarning(ChangePasswordPath, data);
}
