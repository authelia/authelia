// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { screen } from "@testing-library/react";
import i18n from "i18next";

import { renderWithRouter } from "@utils/Testing";
import CompletionView from "@views/ConsentPortal/CompletionView";

vi.mock("@components/HomeButton", () => ({
    default: () => <button data-testid="home-button">Home</button>,
}));

vi.mock("@layouts/LoginLayout", () => ({
    default: (props: any) => (
        <div data-testid="login-layout" data-title={props.title}>
            {props.children}
        </div>
    ),
}));

beforeAll(async () => {
    i18n.addResourceBundle("en", "consent", {
        "An error occurred processing the request": "An error occurred processing the request",
        "Debug Information": "Debug Information",
        Description: "Description",
        Documentation: "Documentation",
        Error: "Error",
        Hint: "Hint",
    });

    await i18n.changeLanguage("en");
});

const renderCompletion = (search: string) =>
    renderWithRouter(<CompletionView />, { path: `/consent/completion${search}` });

it("keeps the scheme of the documentation url", async () => {
    await renderCompletion("?error=invalid_request&error_uri=https%3A%2F%2Fwww.authelia.com%2Fdocs");

    expect(screen.getByText("https://www.authelia.com/docs")).toBeInTheDocument();
});

it("does not attempt to translate the error code", async () => {
    await renderCompletion("?error=access_denied");

    expect(screen.getByText("access_denied")).toBeInTheDocument();
});

it("keeps a colon inside an error description", async () => {
    await renderCompletion(
        "?error=invalid_client&error_description=Client%20authentication%20failed%3A%20bad%20secret",
    );

    expect(screen.getByText("Client authentication failed: bad secret")).toBeInTheDocument();
});
