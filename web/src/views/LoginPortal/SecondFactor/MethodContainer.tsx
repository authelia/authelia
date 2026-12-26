// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { Fragment, ReactNode } from "react";

import { useTranslation } from "react-i18next";

import InformationIcon from "@components/InformationIcon";
import { SecondFactorRequirement } from "@models/Methods";
import Authenticated from "@views/LoginPortal/Authenticated";

export enum State {
    ALREADY_AUTHENTICATED = 1,
    NOT_REGISTERED = 2,
    METHOD = 3,
}

export interface Props {
    id: string;
    title: string;
    registered: boolean;
    explanation: string;
    state: State;
    children: ReactNode;
    secondFactorRequirement?: SecondFactorRequirement;

    onRegisterClick?: () => void;
    onSelectClick?: () => void;
}

const DefaultMethodContainer = function (props: Props) {
    const { t: translate } = useTranslation();

    const registerMessage = props.registered ? translate("Manage devices") : translate("Register device");

    let container: ReactNode;
    let stateClass: string = "";
    switch (props.state) {
        case State.ALREADY_AUTHENTICATED:
            container = <Authenticated />;
            stateClass = "state-already-authenticated";
            break;
        case State.NOT_REGISTERED:
            container = (
                <NotRegisteredContainer
                    canRegister={props.onRegisterClick !== undefined}
                    secondFactorRequirement={props.secondFactorRequirement ?? SecondFactorRequirement.Unknown}
                />
            );
            stateClass = "state-not-registered";
            break;
        case State.METHOD:
            container = <MethodContainer explanation={props.explanation}>{props.children}</MethodContainer>;
            stateClass = "state-method";
            break;
    }

    return (
        <div id={props.id}>
            <h6 className="text-xl font-medium">{props.title}</h6>
            <div id={"2fa-container"} className={`${stateClass} h-[200px]`}>
                <div className="flex h-full w-full flex-wrap content-center items-center justify-center">
                    {container}
                </div>
            </div>
            {props.onSelectClick && props.registered ? (
                <button
                    id={"selection-link"}
                    className="text-base text-primary underline-offset-4 hover:underline"
                    onClick={props.onSelectClick}
                >
                    {translate("Select a Device")}
                </button>
            ) : null}
            {props.onRegisterClick ? (
                <button
                    id={"register-link"}
                    className="text-base text-primary underline-offset-4 hover:underline"
                    onClick={props.onRegisterClick}
                >
                    {registerMessage}
                </button>
            ) : null}
        </div>
    );
};

interface NotRegisteredContainerProps {
    readonly canRegister: boolean;
    readonly secondFactorRequirement: SecondFactorRequirement;
}

function NotRegisteredContainer(props: NotRegisteredContainerProps) {
    const { t: translate } = useTranslation();

    let requirementText: string | undefined;
    let infoText = props.canRegister
        ? translate("Register your first device by clicking on the link below")
        : translate("Contact your administrator to register a device");

    switch (props.secondFactorRequirement) {
        case SecondFactorRequirement.Required:
            requirementText = translate("The resource you're attempting to access requires two-factor authentication");
            break;
        case SecondFactorRequirement.NotRequired:
            requirementText = translate("Two-factor authentication isn't required to continue");

            if (props.canRegister) {
                infoText = translate(
                    "You can register a device now if you want to add a second factor to your account",
                );
            }
            break;
    }

    return (
        <Fragment>
            <div className="mb-4 flex basis-full justify-center">
                <InformationIcon />
            </div>
            {requirementText ? <p className="text-[#5858ff]">{requirementText}</p> : null}
            <p className="text-[#5858ff]">{infoText}</p>
        </Fragment>
    );
}

interface MethodContainerProps {
    readonly explanation: string;
    readonly children: ReactNode;
}

function MethodContainer(props: MethodContainerProps) {
    return (
        <Fragment>
            <div className="mb-4">{props.children}</div>
            <p>{props.explanation}</p>
        </Fragment>
    );
}

export default DefaultMethodContainer;
