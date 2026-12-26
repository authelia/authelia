// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { render, screen } from "@testing-library/react";

import AuthenticatedView from "@views/LoginPortal/AuthenticatedView/AuthenticatedView";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@components/ContinueButton", () => ({
    default: (props: any) => (
        <div data-testid="continue-button" data-url={props.url} data-separator={String(!!props.separator)} />
    ),
}));

vi.mock("@components/LogoutButton", () => ({
    default: () => <button data-testid="logout-button">Logout</button>,
}));

vi.mock("@layouts/MinimalLayout", () => ({
    default: (props: any) => (
        <div data-testid="minimal-layout" data-title={props.title} data-id={props.id}>
            {props.children}
        </div>
    ),
}));

vi.mock("@views/LoginPortal/Authenticated", () => ({
    default: () => <div data-testid="authenticated" />,
}));

it("renders with user display name in title", () => {
    render(<AuthenticatedView userInfo={{ display_name: "John", emails: [], groups: [], method: "totp" } as any} />);
    expect(screen.getByTestId("minimal-layout")).toHaveAttribute("data-title", "Hi John");
});

it("renders logout button and authenticated component", () => {
    render(<AuthenticatedView userInfo={{ display_name: "Jane", emails: [], groups: [], method: "totp" } as any} />);
    expect(screen.getByTestId("logout-button")).toBeInTheDocument();
    expect(screen.getByTestId("authenticated")).toBeInTheDocument();
});

it("gives the layout an identifier of its own rather than the one Authenticated carries", () => {
    render(<AuthenticatedView userInfo={{ display_name: "John", emails: [], groups: [], method: "totp" } as any} />);
    expect(screen.getByTestId("minimal-layout")).toHaveAttribute("data-id", "authenticated-view");
});

it("renders the continue button when there is somewhere to continue to", () => {
    render(
        <AuthenticatedView
            userInfo={{ display_name: "John", emails: [], groups: [], method: "totp" } as any}
            continueURL="https://home.example.com"
        />,
    );
    expect(screen.getByTestId("continue-button")).toHaveAttribute("data-url", "https://home.example.com");
    expect(screen.getByTestId("continue-button")).toHaveAttribute("data-separator", "false");
});

it("does not render the continue button without somewhere to continue to", () => {
    render(<AuthenticatedView userInfo={{ display_name: "John", emails: [], groups: [], method: "totp" } as any} />);
    expect(screen.queryByTestId("continue-button")).not.toBeInTheDocument();
});
