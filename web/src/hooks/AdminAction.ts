// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback, useRef, useState } from "react";

import { useTranslation } from "react-i18next";

import { useNotifications } from "@contexts/NotificationsContext";
import { AdminElevationFailedError, isAdminElevationRequired } from "@services/AdminSessionElevation";
import { getErrorCode, translateErrorCode } from "@services/ErrorCode";

export interface AdminAction {
    pending: boolean;
    run: (_action: () => Promise<void>, _fallback: string) => Promise<void>;
}

/**
 * useAdminAction runs one administrative request at a time. The pending state covers the whole request, including
 * any administrator session elevation prompt and the retry that follows it, and a call made while one is pending is
 * ignored. A failure is notified with the translated error code, quietly when the elevation was not obtained, and not
 * again when obtaining the elevation failed with an error that was already notified.
 */
export function useAdminAction(): AdminAction {
    const { t: translate } = useTranslation("settings");
    const { createErrorNotification, createInfoNotification } = useNotifications();

    const busyRef = useRef(false);
    const [pending, setPending] = useState(false);

    const run = useCallback(
        async (action: () => Promise<void>, fallback: string) => {
            if (busyRef.current) return;

            busyRef.current = true;
            setPending(true);

            try {
                await action();
            } catch (err) {
                console.error(err);

                if (err instanceof AdminElevationFailedError) return;

                if (isAdminElevationRequired(err)) {
                    createInfoNotification(
                        translate("The administrator session was not verified so no changes were made"),
                    );
                } else {
                    createErrorNotification(translateErrorCode(translate, getErrorCode(err), fallback));
                }
            } finally {
                busyRef.current = false;
                setPending(false);
            }
        },
        [createErrorNotification, createInfoNotification, translate],
    );

    return { pending, run };
}
