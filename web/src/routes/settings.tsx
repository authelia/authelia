// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect } from "react";

import { Outlet, createFileRoute, redirect } from "@tanstack/react-router";

import { IndexRoute } from "@constants/Routes";
import { useRouterNavigate } from "@hooks/RouterNavigate";
import { stateQuery, useAutheliaState } from "@hooks/State";
import { userInfoGETQuery } from "@hooks/UserInfo";
import SettingsLayout from "@layouts/SettingsLayout";
import { AuthenticationLevel } from "@services/State";

export const Route = createFileRoute("/settings")({
    beforeLoad: async ({ context, location }) => {
        try {
            const state = await context.queryClient.fetchQuery(stateQuery);

            if (state.authentication_level >= AuthenticationLevel.TwoFactor) {
                return;
            }

            if (state.authentication_level === AuthenticationLevel.OneFactor) {
                const userInfo = await context.queryClient.fetchQuery(userInfoGETQuery);

                if (!userInfo.settings_require_second_factor) {
                    return;
                }
            }
        } catch (err) {
            console.error(err);
        }

        throw redirect({ search: location.search, to: IndexRoute });
    },
    component: SettingsRoute,
});

// The guard only runs on navigation; this sends the user back to sign in when the session ends while a settings page
// is open.
function SettingsRoute() {
    const navigate = useRouterNavigate();
    const { data: state, error } = useAutheliaState();

    useEffect(() => {
        if (error || (state && state.authentication_level < AuthenticationLevel.OneFactor)) {
            navigate(IndexRoute);
        }
    }, [state, error, navigate]);

    return (
        <SettingsLayout>
            {/* Remounting the page on a user change drops what it holds for the previous user, such as generated
                recovery codes, including those from a request still in flight. */}
            <Outlet key={state?.username} />
        </SettingsLayout>
    );
}
