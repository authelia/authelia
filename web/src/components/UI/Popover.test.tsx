// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { Popover, PopoverContent, PopoverTrigger } from "@components/UI/Popover";

it("opens from the trigger and closes on escape", async () => {
    render(
        <Popover>
            <PopoverTrigger>Open</PopoverTrigger>
            <PopoverContent>
                <span>Body</span>
            </PopoverContent>
        </Popover>,
    );

    expect(screen.queryByText("Body")).not.toBeInTheDocument();

    fireEvent.click(screen.getByText("Open"));

    expect(await screen.findByText("Body")).toBeInTheDocument();

    fireEvent.keyDown(screen.getByText("Body"), { key: "Escape" });

    await waitFor(() => expect(screen.queryByText("Body")).not.toBeInTheDocument());
});
