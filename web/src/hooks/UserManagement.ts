// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useRemoteCall } from "@hooks/RemoteCall";
import { getAllUserInfo, getUser, getUserAttributeMetadata } from "@services/UserManagement";

export function useAllUserInfoGET() {
    return useRemoteCall(getAllUserInfo);
}

export function useUserManagementAttributeMetadataGET() {
    return useRemoteCall(getUserAttributeMetadata);
}

export function useUserGET(username: string) {
    return useRemoteCall(() => getUser(username));
}
