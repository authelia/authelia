// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

import SignOut from "@views/LoginPortal/SignOut/SignOut";

export const Route = createFileRoute("/logout")({
    component: SignOut,
});
