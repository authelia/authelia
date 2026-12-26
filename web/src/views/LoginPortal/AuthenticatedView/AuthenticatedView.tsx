// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useTranslation } from "react-i18next";

import ContinueButton from "@components/ContinueButton";
import LogoutButton from "@components/LogoutButton";
import MinimalLayout from "@layouts/MinimalLayout";
import { UserInfo } from "@models/UserInfo";
import Authenticated from "@views/LoginPortal/Authenticated";

export interface Props {
    userInfo: UserInfo;
    continueURL?: string;
}

const AuthenticatedView = function (props: Props) {
    const { t: translate } = useTranslation();

    return (
        <MinimalLayout
            id={"authenticated-view"}
            title={`${translate("Hi")} ${props.userInfo.display_name}`}
            userInfo={props.userInfo}
        >
            <div className="flex flex-col items-center justify-center">
                <div className="w-full">
                    <LogoutButton />
                </div>
                <div className="my-4 w-full rounded-[10px] border border-border p-8">
                    <Authenticated />
                </div>
                {props.continueURL ? <ContinueButton url={props.continueURL} /> : null}
            </div>
        </MinimalLayout>
    );
};

export default AuthenticatedView;
