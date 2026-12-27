// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@components/UI/Dialog";
import { SecuritySubRoute, SettingsRoute } from "@constants/Routes";
import { SignOut } from "@constants/SearchParams";
import { usePortalSearch } from "@hooks/QueryParam";
import { useRouterNavigate } from "@hooks/RouterNavigate";

interface Props {
    open: boolean;
    setClosed: () => void;
}

// Existing sessions aren't affected by a change to the second factor methods, so the user is asked if they want to end
// them. The security settings perform it, as what's required to elevate the session may have just changed.
const SignOutSuggestionDialog = function (props: Props) {
    const { t: translate } = useTranslation("settings");
    const search = usePortalSearch();
    const navigate = useRouterNavigate();

    const handleContinue = () => {
        props.setClosed();
        navigate(`${SettingsRoute}${SecuritySubRoute}`, true, true, true, { ...search, [SignOut]: "true" });
    };

    return (
        <Dialog
            open={props.open}
            onOpenChange={(open) => {
                if (!open) props.setClosed();
            }}
        >
            <DialogContent showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>{translate("Sign Out Other Sessions")}</DialogTitle>
                    <DialogDescription className="my-4">
                        {translate(
                            "You've changed how you sign in, but you're still signed in on your other devices and browsers. If you made this change because someone else may have access to your account, you should sign them out.",
                        )}
                    </DialogDescription>
                </DialogHeader>
                <DialogFooter>
                    <Button id={"sign-out-suggestion-dismiss"} variant={"ghost"} onClick={props.setClosed}>
                        {translate("Not Now")}
                    </Button>
                    <Button id={"sign-out-suggestion-continue"} onClick={handleContinue}>
                        {translate("Sign Out Other Sessions")}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
};

export default SignOutSuggestionDialog;
