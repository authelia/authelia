// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import ResetPasswordStep2 from "@views/ResetPassword/ResetPasswordStep2";

export const Route = createFileRoute("/reset-password/step2")({
    component: ResetPasswordStep2,
});
