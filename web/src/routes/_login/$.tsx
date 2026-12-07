// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { createFileRoute } from "@tanstack/react-router";

// Any other path lands on the login portal, which sends the user where their session belongs.
export const Route = createFileRoute("/_login/$")({
    component: () => null,
});
