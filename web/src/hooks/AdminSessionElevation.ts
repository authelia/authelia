// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { use } from "react";

import { AdminElevationContext, AdminElevationContextValue } from "@contexts/AdminElevationContext";

export function useAdminElevation(): AdminElevationContextValue {
    const context = use(AdminElevationContext);

    if (context === null) {
        throw new Error("useAdminElevation must be used within an AdminElevationContextProvider");
    }

    return context;
}
