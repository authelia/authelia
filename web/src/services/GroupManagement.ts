// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { withAdminElevation } from "@services/AdminSessionElevation";
import { AdminGroupRestPath } from "@services/Api";
import { DeleteWithOptionalResponse, Get, PostWithOptionalResponse } from "@services/Client";

export interface NewGroupRequest {
    name: string;
}

export async function getAllGroups(): Promise<string[]> {
    return withAdminElevation(() => Get<string[]>(AdminGroupRestPath));
}

export async function postNewGroup(groupData: NewGroupRequest) {
    return withAdminElevation(() => PostWithOptionalResponse(AdminGroupRestPath, groupData));
}

export async function deleteGroup(groupName: string) {
    return withAdminElevation(() =>
        DeleteWithOptionalResponse(`${AdminGroupRestPath}/${encodeURIComponent(groupName)}`),
    );
}
