// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useQuery } from "@tanstack/react-query";

import { getAllUserInfo, getUserAttributeMetadata } from "@services/UserManagement";

export function useAllUserInfoGET() {
    return useQuery({ queryFn: getAllUserInfo, queryKey: ["admin", "users"] });
}

export function useUserManagementAttributeMetadataGET(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getUserAttributeMetadata, queryKey: ["admin", "users", "attributes"] });
}
