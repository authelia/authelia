// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useCallback } from "react";

import { useTranslation } from "react-i18next";

import SuccessIcon from "@components/SuccessIcon";
import { Button } from "@components/UI/Button";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@components/UI/Dialog";
import { IndexRoute } from "@constants/Routes";
import { RedirectionURL } from "@constants/SearchParams";
import { useFlowPresent } from "@hooks/Flow";
import { useQueryParam } from "@hooks/QueryParam";
import { useRouterNavigate } from "@hooks/RouterNavigate";

interface Props {
    open: boolean;
    setClosed: () => void;
}

const RedirectAfterEnrollmentDialog = function (props: Props) {
    const { t: translate } = useTranslation("settings");
    const redirectionURL = useQueryParam(RedirectionURL);
    const flowPresent = useFlowPresent();
    const navigate = useRouterNavigate();

    const handleContinue = useCallback(() => {
        props.setClosed();
        navigate(IndexRoute);
    }, [navigate, props]);

    const handleStayHere = useCallback(() => {
        props.setClosed();
    }, [props]);

    if (!props.open || !flowPresent) {
        return null;
    }

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open) handleStayHere();
            }}
        >
            <DialogContent showCloseButton={false} className="sm:max-w-sm w-full">
                <DialogHeader>
                    <DialogTitle>{translate("Multi-Factor Authentication Registered")}</DialogTitle>
                </DialogHeader>
                <div className="flex flex-col items-center gap-2 py-2 text-center">
                    <SuccessIcon />
                    <DialogDescription className="mt-2">
                        {translate("You have successfully added a multi-factor authentication method")}
                    </DialogDescription>
                    <DialogDescription>
                        {translate("Would you like to continue to your originally requested resource?")}
                    </DialogDescription>
                    {redirectionURL ? (
                        <p className="font-bold text-primary break-all text-sm">{redirectionURL}</p>
                    ) : null}
                </div>
                <DialogFooter className="sm:justify-center">
                    <Button id={"dialog-stay-here"} variant={"outline"} color={"secondary"} onClick={handleStayHere}>
                        {translate("Stay Here")}
                    </Button>
                    <Button id={"dialog-continue"} variant={"default"} color={"success"} onClick={handleContinue}>
                        {translate("Continue")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default RedirectAfterEnrollmentDialog;
