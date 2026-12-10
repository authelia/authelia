// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode, useEffect, useRef, useState } from "react";

import { LockKeyhole, ShieldAlert, ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@components/UI/Card";
import { useAdminElevation } from "@hooks/AdminSessionElevation";

interface Props {
    children: ReactNode;
}

function formatRemaining(milliseconds: number) {
    const total = Math.max(0, Math.ceil(milliseconds / 1000));

    return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
}

const RemainingTime = function (props: { expiresAt: number }) {
    const { t: translate } = useTranslation("settings");
    const [now, setNow] = useState(() => Date.now());

    useEffect(() => {
        const interval = setInterval(() => setNow(Date.now()), 1000);

        return () => clearInterval(interval);
    }, []);

    return (
        <span id={"admin-elevation-remaining"} className="text-sm text-muted-foreground">
            {translate("Time remaining")} {formatRemaining(props.expiresAt - now)}
        </span>
    );
};

const AdminElevationGate = function (props: Props) {
    const { t: translate } = useTranslation("settings");
    const { elevated, endSession, ensureElevated, expiresAt, lapses, refresh } = useAdminElevation();

    const [unlocked, setUnlocked] = useState(false);
    const lapsesRef = useRef(lapses);

    if (elevated && !unlocked) setUnlocked(true);

    useEffect(() => {
        refresh();
    }, [refresh]);

    useEffect(() => {
        if (lapses === lapsesRef.current) return;

        lapsesRef.current = lapses;

        ensureElevated();
    }, [ensureElevated, lapses]);

    const handleEnd = async () => {
        if (await endSession()) setUnlocked(false);
    };

    if (!unlocked) {
        return (
            <Card id={"admin-elevation-locked"} className="mx-auto mt-8 max-w-lg">
                <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                        <LockKeyhole className="size-5 text-primary" />
                        {translate("Administrator Verification")}
                    </CardTitle>
                    <CardDescription>
                        {translate("Administrative actions require a verified administrator session")}
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <Button id={"admin-elevation-start"} onClick={() => ensureElevated()}>
                        {translate("Verify")}
                    </Button>
                </CardContent>
            </Card>
        );
    }

    return (
        <div className="flex flex-col">
            <div
                id={"admin-elevation-status"}
                className="mb-2 flex shrink-0 items-center justify-between gap-2 px-4 sm:px-0"
            >
                {elevated ? (
                    <span className="flex items-center gap-2 text-sm text-muted-foreground">
                        <ShieldCheck className="size-4 text-primary" />
                        {translate("The administrator session is verified")}
                    </span>
                ) : (
                    <span
                        id={"admin-elevation-lapsed"}
                        role={"status"}
                        className="flex items-center gap-2 text-sm text-destructive"
                    >
                        <ShieldAlert className="size-4" />
                        {translate(
                            "The administrator session is no longer verified and further administrative actions will ask you to verify it again",
                        )}
                    </span>
                )}
                {elevated ? (
                    <div className="flex items-center gap-2">
                        <RemainingTime key={expiresAt} expiresAt={expiresAt} />
                        <Button id={"admin-elevation-end"} variant={"outline"} size={"sm"} onClick={handleEnd}>
                            {translate("End administrator session")}
                        </Button>
                    </div>
                ) : (
                    <Button
                        id={"admin-elevation-reverify"}
                        variant={"outline"}
                        size={"sm"}
                        onClick={() => ensureElevated()}
                    >
                        {translate("Verify")}
                    </Button>
                )}
            </div>
            {props.children}
        </div>
    );
};

export default AdminElevationGate;
