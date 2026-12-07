// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback } from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";

import { getAllUserInfo, getUserAttributeMetadata } from "@services/UserManagement";

const usersQueryKey = ["admin", "users"];

export function useAllUserInfoGET() {
    return useQuery({ queryFn: getAllUserInfo, queryKey: usersQueryKey });
}

// A refetch joins a first fetch that is still running instead of replacing it, so after a change that fetch is
// cancelled first; its response could predate the change.
export function useRefreshAllUserInfo() {
    const queryClient = useQueryClient();

    return useCallback(async () => {
        await queryClient.cancelQueries({ exact: true, queryKey: usersQueryKey });
        await queryClient.refetchQueries({ exact: true, queryKey: usersQueryKey });
    }, [queryClient]);
}

export function useUserManagementAttributeMetadataGET(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getUserAttributeMetadata, queryKey: ["admin", "users", "attributes"] });
}
