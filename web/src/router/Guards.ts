// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ParsedLocation, redirect } from "@tanstack/react-router";

import { IndexRoute, SettingsRoute } from "@constants/Routes";
import { stateQuery } from "@hooks/State";
import { userInfoGETQuery } from "@hooks/UserInfo";
import { Administration } from "@models/UserInfo";
import { queryClient } from "@services/QueryClient";
import { AuthenticationLevel } from "@services/State";
import { getExternalIdentityLogin, getResetPassword, getResetPasswordCustomURL } from "@utils/Configuration";

interface GuardContext {
    location: ParsedLocation;
}

export async function requireOneFactor({ location }: GuardContext) {
    try {
        const state = await queryClient.fetchQuery(stateQuery);

        if (state.authentication_level >= AuthenticationLevel.OneFactor) {
            return;
        }
    } catch (err) {
        console.error(err);
    }

    throw redirect({ search: location.search, to: IndexRoute });
}

export function requireAdministration(requires: keyof Administration) {
    return async function ({ location }: GuardContext) {
        try {
            const userInfo = await queryClient.fetchQuery(userInfoGETQuery);

            if (userInfo.administration?.[requires] === true) {
                return;
            }
        } catch (err) {
            console.error(err);
        }

        throw redirect({ search: location.search, to: SettingsRoute });
    };
}

export function requireExternalIdentityLogin({ location }: GuardContext) {
    if (!getExternalIdentityLogin()) {
        throw redirect({ search: location.search, to: SettingsRoute });
    }
}

export function requireResetPasswordSelfService() {
    if (!getResetPassword() || getResetPasswordCustomURL() !== "") {
        throw redirect({ replace: true, to: IndexRoute });
    }
}
