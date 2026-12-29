// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import {
    getDuoSelfEnrollment,
    getExternalIdentityLogin,
    getFederationLogin,
    getFederationUpstreamHost,
    getPasskeyLogin,
    getRegistrationURL,
    getRememberMe,
    getResetPassword,
    getResetPasswordCustomURL,
} from "@utils/Configuration";
import LoginPortal from "@views/LoginPortal/LoginPortal";

export const Route = createFileRoute("/_login")({
    component: LoginRoute,
});

function LoginRoute() {
    return (
        <LoginPortal
            duoSelfEnrollment={getDuoSelfEnrollment()}
            externalIdentityLogin={getExternalIdentityLogin()}
            federationLogin={getFederationLogin()}
            federationUpstreamHost={getFederationUpstreamHost()}
            passkeyLogin={getPasskeyLogin()}
            rememberMe={getRememberMe()}
            resetPassword={getResetPassword()}
            resetPasswordCustomURL={getResetPasswordCustomURL()}
            registrationURL={getRegistrationURL()}
        />
    );
}
