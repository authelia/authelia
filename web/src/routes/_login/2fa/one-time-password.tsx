// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { OneTimePasswordMethodView } from "@views/LoginPortal/SecondFactor/SecondFactorForm";

export const Route = createFileRoute("/_login/2fa/one-time-password")({
    component: OneTimePasswordMethodView,
});
