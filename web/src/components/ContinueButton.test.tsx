// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { render, screen } from "@testing-library/react";

import ContinueButton from "@components/ContinueButton";

it("labels the button without the target so it never overflows", () => {
    render(<ContinueButton url="https://home.example.com:8443/dashboard?a=1" />);

    expect(screen.getByRole("link")).toHaveTextContent(/^Continue$/);
});

it("shows the host of the target below the button and describes the button with it", () => {
    render(<ContinueButton url="https://home.example.com:8443/dashboard?a=1" />);

    expect(screen.getByText("home.example.com:8443")).toBeInTheDocument();
    expect(screen.queryByText(/dashboard/)).not.toBeInTheDocument();
    expect(screen.getByRole("link")).toHaveAccessibleDescription("home.example.com:8443");
});

it("separates the button from what's above it only when asked to", () => {
    const { rerender } = render(<ContinueButton url="https://home.example.com" />);

    expect(screen.queryByText("or")).not.toBeInTheDocument();

    rerender(<ContinueButton url="https://home.example.com" separator />);

    expect(screen.getByText("or")).toBeInTheDocument();
});

it("links to the whole target", () => {
    render(<ContinueButton url="https://home.example.com/dashboard?a=1#top" />);

    expect(screen.getByRole("link", { name: "Continue" })).toHaveAttribute(
        "href",
        "https://home.example.com/dashboard?a=1#top",
    );
});

it("shows the whole target when it can't be parsed", () => {
    render(<ContinueButton url="not a url" />);

    expect(screen.getByText("not a url")).toBeInTheDocument();
});
