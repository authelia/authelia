// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, screen } from "@testing-library/react";

import { renderWithRouter } from "@utils/Testing";
import CompletionView from "@views/ConsentPortal/CompletionView";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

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

const renderCompletion = (search: string) =>
    renderWithRouter(<CompletionView />, { path: `/consent/completion${search}` });

it("renders accepted decision title", async () => {
    await renderCompletion("?decision=accepted");

    expect(screen.getByTestId("login-layout")).toHaveAttribute("data-title", "Consent has been accepted and processed");
});

it("renders rejected decision title", async () => {
    await renderCompletion("?decision=rejected");

    expect(screen.getByTestId("login-layout")).toHaveAttribute("data-title", "Consent has been rejected and processed");
});

it("renders error title and error details when error param is present", async () => {
    await renderCompletion("?error=invalid_request&error_description=Bad+request&error_hint=Check+params");

    expect(screen.getByTestId("login-layout")).toHaveAttribute(
        "data-title",
        "An error occurred processing the request",
    );
    expect(screen.getByText(/invalid_request/)).toBeInTheDocument();
    expect(screen.getByText(/Bad request/)).toBeInTheDocument();
    expect(screen.getByText(/Check params/)).toBeInTheDocument();
});

it("renders home button", async () => {
    await renderCompletion("?decision=accepted");

    expect(screen.getByTestId("home-button")).toBeInTheDocument();
});

it("marks an accepted decision as successful", async () => {
    await renderCompletion("?decision=accepted");

    expect(screen.getByTestId("openid-completion-outcome")).toHaveAttribute("data-outcome", "accepted");
});

it("marks a rejected decision", async () => {
    await renderCompletion("?decision=rejected");

    expect(screen.getByTestId("openid-completion-outcome")).toHaveAttribute("data-outcome", "rejected");
});

it("marks an errored request", async () => {
    await renderCompletion("?error=invalid_request");

    expect(screen.getByTestId("openid-completion-outcome")).toHaveAttribute("data-outcome", "error");
});

it("labels each error detail", async () => {
    await renderCompletion("?error=invalid_request&error_description=Bad+request&error_hint=Check+params");

    expect(screen.getByText("Error")).toBeInTheDocument();
    expect(screen.getByText("Description")).toBeInTheDocument();
    expect(screen.getByText("Hint")).toBeInTheDocument();
});

it("omits error details that were not supplied", async () => {
    await renderCompletion("?error=invalid_request");

    expect(screen.queryByText("Description")).not.toBeInTheDocument();
    expect(screen.queryByText("Hint")).not.toBeInTheDocument();
    expect(screen.queryByText("Documentation")).not.toBeInTheDocument();
});

it("hides debug information behind a disclosure", async () => {
    await renderCompletion("?error=invalid_request&error_debug=stack+trace+here");

    expect(screen.queryByText("stack trace here")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Debug Information" })).toBeInTheDocument();
});

it("reveals debug information when the disclosure is opened", async () => {
    await renderCompletion("?error=invalid_request&error_debug=stack+trace+here");

    fireEvent.click(screen.getByRole("button", { name: "Debug Information" }));

    expect(screen.getByText("stack trace here")).toBeInTheDocument();
});

it("does not render a debug disclosure when there is nothing to debug", async () => {
    await renderCompletion("?error=invalid_request");

    expect(screen.queryByRole("button", { name: "Debug Information" })).not.toBeInTheDocument();
});
