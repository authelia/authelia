// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import { SecondFactorRequirement } from "@models/Methods";
import MethodContainer, { State } from "@views/LoginPortal/SecondFactor/MethodContainer";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@components/InformationIcon", () => ({
    default: () => <div data-testid="info-icon" />,
}));

vi.mock("@views/LoginPortal/Authenticated", () => ({
    default: () => <div data-testid="authenticated" />,
}));

it("renders authenticated state", () => {
    render(
        <MethodContainer id="test" title="TOTP" registered={true} explanation="" state={State.ALREADY_AUTHENTICATED}>
            <div />
        </MethodContainer>,
    );
    expect(screen.getByTestId("authenticated")).toBeInTheDocument();
});

it("renders not registered state", () => {
    render(
        <MethodContainer
            id="test"
            title="TOTP"
            registered={false}
            explanation=""
            state={State.NOT_REGISTERED}
            onRegisterClick={vi.fn()}
        >
            <div />
        </MethodContainer>,
    );
    expect(screen.getByText("Register your first device by clicking on the link below")).toBeInTheDocument();
});

it("renders method state with children and explanation", () => {
    render(
        <MethodContainer id="test" title="TOTP" registered={true} explanation="Enter your code" state={State.METHOD}>
            <div data-testid="method-child" />
        </MethodContainer>,
    );
    expect(screen.getByTestId("method-child")).toBeInTheDocument();
    expect(screen.getByText("Enter your code")).toBeInTheDocument();
});

it("renders register link and calls onRegisterClick when clicked", () => {
    const onRegisterClick = vi.fn();
    render(
        <MethodContainer
            id="test"
            title="TOTP"
            registered={false}
            explanation=""
            state={State.METHOD}
            onRegisterClick={onRegisterClick}
        >
            <div />
        </MethodContainer>,
    );
    const link = screen.getByText("Register device");
    expect(link).toBeInTheDocument();
    fireEvent.click(link);
    expect(onRegisterClick).toHaveBeenCalledTimes(1);
});

it("renders manage devices link and calls onRegisterClick when clicked", () => {
    const onRegisterClick = vi.fn();
    render(
        <MethodContainer
            id="test"
            title="TOTP"
            registered={true}
            explanation=""
            state={State.METHOD}
            onRegisterClick={onRegisterClick}
        >
            <div />
        </MethodContainer>,
    );
    const link = screen.getByText("Manage devices");
    expect(link).toBeInTheDocument();
    fireEvent.click(link);
    expect(onRegisterClick).toHaveBeenCalledTimes(1);
});

it("renders the device selection link when a handler is provided and the user is registered", () => {
    const onSelectClick = vi.fn();

    render(
        <MethodContainer
            id="test"
            title="Security Key"
            registered={true}
            explanation="Touch it"
            state={State.METHOD}
            onSelectClick={onSelectClick}
        >
            <div />
        </MethodContainer>,
    );

    fireEvent.click(screen.getByText("Select a Device"));

    expect(onSelectClick).toHaveBeenCalledTimes(1);
});

it("omits the device selection link when the user is not registered", () => {
    render(
        <MethodContainer
            id="test"
            title="Security Key"
            registered={false}
            explanation="Touch it"
            state={State.METHOD}
            onSelectClick={vi.fn()}
        >
            <div />
        </MethodContainer>,
    );

    expect(screen.queryByText("Select a Device")).not.toBeInTheDocument();
});

it("omits the device selection link without a handler", () => {
    render(
        <MethodContainer id="test" title="Security Key" registered={true} explanation="Touch it" state={State.METHOD}>
            <div />
        </MethodContainer>,
    );

    expect(screen.queryByText("Select a Device")).not.toBeInTheDocument();
});

it("renders the administrator prompt and omits the register link without a register handler", () => {
    render(
        <MethodContainer id="test" title="推送通知" registered={false} explanation="" state={State.NOT_REGISTERED}>
            <div />
        </MethodContainer>,
    );

    expect(screen.getByText("Contact your administrator to register a device")).toBeInTheDocument();
    expect(document.getElementById("register-link")).toBeNull();
});

it("renders the self registration prompt and register link with a register handler", () => {
    const onRegisterClick = vi.fn();

    render(
        <MethodContainer
            id="test"
            title="推送通知"
            registered={false}
            explanation=""
            state={State.NOT_REGISTERED}
            onRegisterClick={onRegisterClick}
        >
            <div />
        </MethodContainer>,
    );

    expect(screen.getByText("Register your first device by clicking on the link below")).toBeInTheDocument();

    fireEvent.click(screen.getByText("Register device"));

    expect(onRegisterClick).toHaveBeenCalledTimes(1);
});

it("omits the register link for a registered method without a register handler", () => {
    render(
        <MethodContainer id="test" title="Push Notification" registered={true} explanation="" state={State.METHOD}>
            <div />
        </MethodContainer>,
    );

    expect(document.getElementById("register-link")).toBeNull();
    expect(screen.queryByText("Manage devices")).not.toBeInTheDocument();
});

describe("not registered message", () => {
    const required = "The resource you're attempting to access requires two-factor authentication";
    const notRequired = "Two-factor authentication isn't required to continue";
    const registerFirst = "Register your first device by clicking on the link below";
    const registerOptional = "You can register a device now if you want to add a second factor to your account";
    const contactAdministrator = "Contact your administrator to register a device";

    const renderNotRegistered = (secondFactorRequirement?: SecondFactorRequirement, canRegister = true) =>
        render(
            <MethodContainer
                id="test"
                title="TOTP"
                registered={false}
                explanation=""
                state={State.NOT_REGISTERED}
                secondFactorRequirement={secondFactorRequirement}
                onRegisterClick={canRegister ? vi.fn() : undefined}
            >
                <div />
            </MethodContainer>,
        );

    it("says nothing about the requirement when it's unknown", () => {
        renderNotRegistered();

        expect(screen.queryByText(required)).not.toBeInTheDocument();
        expect(screen.queryByText(notRequired)).not.toBeInTheDocument();
        expect(screen.getByText(registerFirst)).toBeInTheDocument();
    });

    it("says the resource requires two-factor authentication when it's required", () => {
        renderNotRegistered(SecondFactorRequirement.Required);

        expect(screen.getByText(required)).toBeInTheDocument();
        expect(screen.getByText(registerFirst)).toBeInTheDocument();
    });

    it("says two-factor authentication isn't required and registering is optional when it isn't required", () => {
        renderNotRegistered(SecondFactorRequirement.NotRequired);

        expect(screen.getByText(notRequired)).toBeInTheDocument();
        expect(screen.getByText(registerOptional)).toBeInTheDocument();
        expect(screen.queryByText(registerFirst)).not.toBeInTheDocument();
        expect(screen.queryByText(required)).not.toBeInTheDocument();
    });

    it("keeps the administrator prompt when it isn't required and the user can't register", () => {
        renderNotRegistered(SecondFactorRequirement.NotRequired, false);

        expect(screen.getByText(notRequired)).toBeInTheDocument();
        expect(screen.getByText(contactAdministrator)).toBeInTheDocument();
    });
});
