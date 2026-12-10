// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { queryOptions, useQuery } from "@tanstack/react-query";

import { getUserInfo, postUserInfo } from "@services/UserInfo";

export const userInfoPOSTQuery = queryOptions({ queryFn: postUserInfo, queryKey: ["user", "info", "POST"] });

export const userInfoGETQuery = queryOptions({ queryFn: getUserInfo, queryKey: ["user", "info", "GET"] });

export function useUserInfoPOST(enabled: boolean = true) {
    return useQuery({ ...userInfoPOSTQuery, enabled });
}

export function useUserInfoGET(enabled: boolean = true) {
    return useQuery({ ...userInfoGETQuery, enabled });
}
