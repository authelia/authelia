// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { MobileCredentialMethodView } from "@views/LoginPortal/SecondFactor/SecondFactorForm";

export const Route = createFileRoute("/_login/2fa/app")({
    component: MobileCredentialMethodView,
});
