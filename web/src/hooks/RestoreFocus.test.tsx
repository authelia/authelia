// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useRef, useState } from "react";

import { act, fireEvent, render, screen } from "@testing-library/react";

import { useRestoreFocus } from "@hooks/RestoreFocus";

const Form = () => {
    const [disabled, setDisabled] = useState(false);
    const inputRef = useRef<HTMLInputElement | null>(null);
    const { captureFocus, restoreFocus } = useRestoreFocus(disabled);

    return (
        <div data-testid="container" tabIndex={-1}>
            <input ref={inputRef} data-testid="input" disabled={disabled} />
            <button
                data-testid="start"
                onClick={() => {
                    captureFocus();
                    setDisabled(true);
                }}
            />
            <button data-testid="fail" onClick={() => restoreFocus(inputRef)} />
            <button data-testid="enable" onClick={() => setDisabled(false)} />
            <button data-testid="other" />
        </div>
    );
};

const click = (id: string) => fireEvent.click(screen.getByTestId(id));
const focus = (id: string) => act(() => screen.getByTestId(id).focus());

const start = () => {
    render(<Form />);
    focus("start");
    click("start");
};

afterEach(() => {
    vi.restoreAllMocks();
});

it("focuses the input when focus did not move", () => {
    start();
    click("enable");
    click("fail");

    expect(screen.getByTestId("input")).toHaveFocus();
});

it("focuses the input when the browser moved focus to the body", () => {
    start();
    act(() => screen.getByTestId("start").blur());
    click("enable");
    click("fail");

    expect(screen.getByTestId("input")).toHaveFocus();
});

it("focuses the input when focus fell back to a containing element", () => {
    start();
    focus("container");
    click("enable");
    click("fail");

    expect(screen.getByTestId("input")).toHaveFocus();
});

it("waits for the input to be enabled", () => {
    start();
    click("fail");

    expect(screen.getByTestId("input")).not.toHaveFocus();

    click("enable");

    expect(screen.getByTestId("input")).toHaveFocus();
});

it("does not take focus from another element", () => {
    start();
    focus("other");
    click("enable");
    click("fail");

    expect(screen.getByTestId("other")).toHaveFocus();
});

it("handles a failure only once", () => {
    start();
    click("enable");
    click("fail");
    focus("start");
    click("start");
    click("enable");

    expect(screen.getByTestId("start")).toHaveFocus();
});

it("waits for the user to return to the page", () => {
    start();

    const hasFocus = vi.spyOn(document, "hasFocus").mockReturnValue(false);

    click("enable");
    click("fail");

    expect(screen.getByTestId("input")).not.toHaveFocus();

    hasFocus.mockReturnValue(true);
    fireEvent.focus(window);

    expect(screen.getByTestId("input")).toHaveFocus();
});

it("stops waiting for the user to return when unmounted", () => {
    const { unmount } = render(<Form />);
    const focused = vi.spyOn(screen.getByTestId("input"), "focus");

    vi.spyOn(document, "hasFocus").mockReturnValue(false);
    click("fail");
    unmount();
    fireEvent.focus(window);

    expect(focused).not.toHaveBeenCalled();
});
