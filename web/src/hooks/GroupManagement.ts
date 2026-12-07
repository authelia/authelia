// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useQuery } from "@tanstack/react-query";

import { getAllGroups } from "@services/GroupManagement";

export function useAllGroupsGET(enabled: boolean = true) {
    return useQuery({ enabled, queryFn: getAllGroups, queryKey: ["admin", "groups"] });
}
