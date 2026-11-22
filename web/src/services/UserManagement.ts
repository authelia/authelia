// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { UserDetailsExtended } from "@models/UserManagement.js";
import { withAdminElevation } from "@services/AdminSessionElevation";
import {
    AdminChangePasswordRestSubPath,
    AdminSendResetPasswordEmailRestSubPath,
    AdminUserAttributeMetadataPath,
    AdminUserRestPath,
} from "@services/Api";
import { DeleteWithOptionalResponse, Get, PatchWithOptionalResponse, PostWithOptionalResponse } from "@services/Client";

export type AttributeType = "checkbox" | "date" | "email" | "groups" | "number" | "password" | "tel" | "text" | "url";

export interface AttributeMetadata {
    type: AttributeType;
    multiple?: boolean;
}

export interface UserAttributeMetadataBody {
    required_attributes: string[];
    supported_attributes: Record<string, AttributeMetadata>;
}

export async function getUserAttributeMetadata(): Promise<UserAttributeMetadataBody> {
    return withAdminElevation(() => Get<UserAttributeMetadataBody>(AdminUserAttributeMetadataPath));
}

export async function getAllUserInfo(): Promise<UserDetailsExtended[]> {
    return withAdminElevation(() => Get<UserDetailsExtended[]>(AdminUserRestPath));
}

export async function getUser(username: string): Promise<UserDetailsExtended> {
    return withAdminElevation(() => Get<UserDetailsExtended>(`${AdminUserRestPath}/${encodeURIComponent(username)}`));
}

export async function patchChangeUser(username: string, userData: Partial<UserDetailsExtended>, updateMask: string[]) {
    const data = { ...userData };
    if (!data.password) {
        delete data.password;
    }

    const query = new URLSearchParams({ update_mask: updateMask.join(",") });

    return withAdminElevation(() =>
        PatchWithOptionalResponse(`${AdminUserRestPath}/${encodeURIComponent(username)}?${query.toString()}`, data),
    );
}

// postNewUser uses the rest api to create a new user.
export async function postNewUser(userData: UserDetailsExtended) {
    return withAdminElevation(() => PostWithOptionalResponse(AdminUserRestPath, userData));
}

// deleteUser uses the rest api to delete an existing user.
export async function deleteUser(username: string) {
    return withAdminElevation(() => DeleteWithOptionalResponse(`${AdminUserRestPath}/${encodeURIComponent(username)}`));
}

export async function postChangePasswordForUser(username: string, password: string) {
    return withAdminElevation(() =>
        PostWithOptionalResponse(
            `${AdminUserRestPath}/${encodeURIComponent(username)}${AdminChangePasswordRestSubPath}`,
            {
                password,
            },
        ),
    );
}

export async function postSendResetPasswordEmailForUser(username: string) {
    return withAdminElevation(() =>
        PostWithOptionalResponse(
            `${AdminUserRestPath}/${encodeURIComponent(username)}${AdminSendResetPasswordEmailRestSubPath}`,
        ),
    );
}
