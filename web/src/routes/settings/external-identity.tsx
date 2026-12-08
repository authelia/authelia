// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute, redirect } from "@tanstack/react-router";

import { SettingsRoute } from "@constants/Routes";
import { getExternalIdentityLogin } from "@utils/Configuration";
import ExternalIdentityView from "@views/Settings/ExternalIdentity/ExternalIdentityView";

export const Route = createFileRoute("/settings/external-identity")({
    beforeLoad: ({ location }) => {
        if (!getExternalIdentityLogin()) {
            throw redirect({ search: location.search, to: SettingsRoute });
        }
    },
    component: ExternalIdentityView,
});
