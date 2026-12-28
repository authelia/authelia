// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useTranslation } from "react-i18next";

import { ConsentAccessMode } from "@services/ConsentOpenIDConnect";
import { formatDuration } from "@utils/Duration";

export interface Props {
    lifespan?: number;
    mode?: ConsentAccessMode;
}

function DecisionFormAccess({ lifespan, mode }: Props) {
    const { t: translate } = useTranslation(["consent"]);

    if (!mode) {
        return null;
    }

    const duration = lifespan ? formatDuration(lifespan) : "";

    const message = () => {
        switch (mode) {
            case "offline":
                return duration
                    ? translate("It can keep this access for up to {{duration}}, even after you sign out", { duration })
                    : translate("It can keep this access until it is revoked, even after you sign out");
            case "online":
                return translate(
                    "It can keep this access while you are signed in, and for up to {{duration}} afterwards",
                    {
                        duration,
                    },
                );
            case "token":
                return translate("It can keep this access for up to {{duration}}", { duration });
        }
    };

    return (
        <p id={"openid-consent-access"} className="text-left text-sm text-muted-foreground">
            {message()}
        </p>
    );
}

export default DecisionFormAccess;
