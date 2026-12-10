// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { screen } from "@testing-library/react";

import { renderHookWithRouter, renderWithRouter } from "@utils/Testing";

const Greeting = ({ name }: { name: string }) => <div>hello {name}</div>;

it("shows the replacement element on rerender without navigating", async () => {
    const { rerender, router } = await renderWithRouter(<Greeting name="john" />, { path: "/settings" });

    expect(await screen.findByText("hello john")).toBeInTheDocument();

    rerender(<Greeting name="jane" />);

    expect(await screen.findByText("hello jane")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/settings");
});

it("runs the hook again on rerender", async () => {
    let name = "john";

    const { rerender, result } = await renderHookWithRouter(() => name);

    expect(result.current).toBe("john");

    name = "jane";
    rerender();

    expect(result.current).toBe("jane");
});
