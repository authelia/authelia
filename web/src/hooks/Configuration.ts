// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { queryOptions, useQuery } from "@tanstack/react-query";

import { getConfiguration } from "@services/Configuration";

export const configurationQuery = queryOptions({ queryFn: getConfiguration, queryKey: ["configuration"] });

export function useConfiguration(enabled: boolean = true) {
    return useQuery({ ...configurationQuery, enabled });
}
