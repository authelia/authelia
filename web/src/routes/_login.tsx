// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import {
    getDuoSelfEnrollment,
    getExternalIdentityLogin,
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
            passkeyLogin={getPasskeyLogin()}
            rememberMe={getRememberMe()}
            resetPassword={getResetPassword()}
            resetPasswordCustomURL={getResetPasswordCustomURL()}
            registrationURL={getRegistrationURL()}
        />
    );
}
