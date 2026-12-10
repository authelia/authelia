// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute, redirect } from "@tanstack/react-router";

import { IndexRoute } from "@constants/Routes";
import { getResetPassword, getResetPasswordCustomURL } from "@utils/Configuration";
import ResetPasswordStep1 from "@views/ResetPassword/ResetPasswordStep1";

export const Route = createFileRoute("/reset-password/step1")({
    beforeLoad: () => {
        if (!getResetPassword() || getResetPasswordCustomURL() !== "") {
            throw redirect({ replace: true, to: IndexRoute });
        }
    },
    component: ResetPasswordStep1,
});
