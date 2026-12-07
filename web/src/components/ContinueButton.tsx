// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ArrowRight } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Button } from "@components/UI/Button";
import { Separator } from "@components/UI/Separator";
import { useRedirector } from "@hooks/Redirector";

export interface Props {
    url: string;
    separator?: boolean;
}

const ContinueButton = function (props: Props) {
    const { t: translate } = useTranslation();
    const redirector = useRedirector();

    return (
        <div className="mb-4 flex w-full flex-col gap-4">
            {props.separator ? (
                <div className="flex items-center">
                    <Separator className="flex-1" />
                    <span className="px-3 text-sm uppercase text-muted-foreground">{translate("or")}</span>
                    <Separator className="flex-1" />
                </div>
            ) : null}
            <div className="flex flex-col gap-2">
                <Button
                    id={"continue-button"}
                    variant={"default"}
                    className="w-full"
                    aria-describedby={"continue-target"}
                    onClick={() => redirector(props.url)}
                >
                    {translate("Continue")}
                    <ArrowRight />
                </Button>
                <p id={"continue-target"} className="text-sm break-all text-muted-foreground">
                    {hostOf(props.url)}
                </p>
            </div>
        </div>
    );
};

function hostOf(url: string) {
    try {
        return new URL(url).host;
    } catch {
        return url;
    }
}

export default ContinueButton;
