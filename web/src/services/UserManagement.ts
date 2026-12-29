// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { CreateUserRequest, UserDetailsExtended } from "@models/UserManagement.js";
import { withAdminElevation } from "@services/AdminSessionElevation";
import {
    AdminChangePasswordRestSubPath,
    AdminSendResetPasswordEmailRestSubPath,
    AdminSignOutRestSubPath,
    AdminUserAttributeMetadataPath,
    AdminUserRestPath,
} from "@services/Api";
import {
    DeleteWithWarning,
    Get,
    PatchWithOptionalResponse,
    PostWithOptionalResponse,
    PostWithWarning,
    WarningResult,
} from "@services/Client";

export type AttributeType = "checkbox" | "date" | "email" | "groups" | "number" | "password" | "tel" | "text" | "url";

export interface AttributeMetadata {
    type: AttributeType;
    multiple?: boolean;
}

export interface NameRuleBody {
    pattern: string;
    email_pattern?: string;
    min_length: number;
    max_length: number;
}

export interface UserAttributeMetadataBody {
    required_attributes: string[];
    supported_attributes: Record<string, AttributeMetadata>;
    username_rule?: NameRuleBody;
    group_rule?: NameRuleBody;
}

export async function getUserAttributeMetadata(): Promise<UserAttributeMetadataBody> {
    return withAdminElevation(() => Get<UserAttributeMetadataBody>(AdminUserAttributeMetadataPath));
}

export async function getAllUserInfo(): Promise<UserDetailsExtended[]> {
    return withAdminElevation(() => Get<UserDetailsExtended[]>(AdminUserRestPath));
}

export async function patchChangeUser(username: string, userData: Partial<UserDetailsExtended>, updateMask: string[]) {
    const query = new URLSearchParams({ update_mask: updateMask.join(",") });

    return withAdminElevation(() =>
        PatchWithOptionalResponse(`${AdminUserRestPath}/${encodeURIComponent(username)}?${query.toString()}`, userData),
    );
}

// postNewUser uses the rest api to create a new user.
export async function postNewUser(userData: CreateUserRequest): Promise<WarningResult> {
    return withAdminElevation(() => PostWithWarning(AdminUserRestPath, userData));
}

// deleteUser uses the rest api to delete an existing user.
export async function deleteUser(username: string): Promise<WarningResult> {
    return withAdminElevation(() => DeleteWithWarning(`${AdminUserRestPath}/${encodeURIComponent(username)}`));
}

export async function postChangePasswordForUser(username: string, password: string): Promise<WarningResult> {
    return withAdminElevation(() =>
        PostWithWarning(`${AdminUserRestPath}/${encodeURIComponent(username)}${AdminChangePasswordRestSubPath}`, {
            password,
        }),
    );
}

export async function postChangePasswordForUserLogoutEverywhere(username: string, password: string) {
    return withAdminElevation(() =>
        PostWithWarning(`${AdminUserRestPath}/${encodeURIComponent(username)}${AdminChangePasswordRestSubPath}`, {
            logout_everywhere: true,
            password,
        }),
    );
}

export async function postSignOutUser(username: string, everywhere: boolean): Promise<WarningResult> {
    return withAdminElevation(() =>
        PostWithWarning(`${AdminUserRestPath}/${encodeURIComponent(username)}${AdminSignOutRestSubPath}`, {
            logout_everywhere: everywhere,
        }),
    );
}

export async function postSendResetPasswordEmailForUser(username: string) {
    return withAdminElevation(() =>
        PostWithOptionalResponse(
            `${AdminUserRestPath}/${encodeURIComponent(username)}${AdminSendResetPasswordEmailRestSubPath}`,
        ),
    );
}
