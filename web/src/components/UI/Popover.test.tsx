// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import { Popover, PopoverClose, PopoverContent, PopoverTrigger } from "@components/UI/Popover";

it("opens from the trigger and closes from the close button", async () => {
    render(
        <Popover>
            <PopoverTrigger>Open</PopoverTrigger>
            <PopoverContent>
                <span>Body</span>
                <PopoverClose>Done</PopoverClose>
            </PopoverContent>
        </Popover>,
    );

    expect(screen.queryByText("Body")).not.toBeInTheDocument();

    fireEvent.click(screen.getByText("Open"));

    expect(await screen.findByText("Body")).toBeInTheDocument();
    expect(screen.getByText("Done")).toHaveAttribute("data-slot", "popover-close");

    fireEvent.click(screen.getByText("Done"));

    await waitFor(() => expect(screen.queryByText("Body")).not.toBeInTheDocument());
});
