// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import { PushNotificationMethodView } from "@views/LoginPortal/SecondFactor/SecondFactorForm";

export const Route = createFileRoute("/_login/2fa/push-notification")({
    component: PushNotificationMethodView,
});
