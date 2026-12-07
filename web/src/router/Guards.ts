// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ParsedLocation, redirect } from "@tanstack/react-router";

import { SettingsRoute } from "@constants/Routes";
import { userInfoGETQuery } from "@hooks/UserInfo";
import { Administration } from "@models/UserInfo";
import { RouterContext } from "@root/routes/__root";

interface GuardOptions {
    context: RouterContext;
    location: ParsedLocation;
}

export function requireAdministration(requires: keyof Administration) {
    return async function ({ context, location }: GuardOptions) {
        try {
            const userInfo = await context.queryClient.fetchQuery(userInfoGETQuery);

            if (userInfo.administration?.[requires] === true) {
                return;
            }
        } catch (err) {
            console.error(err);
        }

        throw redirect({ search: location.search, to: SettingsRoute });
    };
}
