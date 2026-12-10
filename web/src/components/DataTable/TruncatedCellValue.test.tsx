// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { TruncatedCellValue } from "@components/DataTable/TruncatedCellValue";
import { TooltipProvider } from "@components/UI/Tooltip";

let scrollWidth = 0;
let clientWidth = 0;
let observerCallbacks: (() => void)[] = [];
const disconnect = vi.fn();
const observe = vi.fn();

class FakeResizeObserver {
    constructor(callback: () => void) {
        observerCallbacks.push(callback);
    }

    disconnect = disconnect;
    observe = observe;
}

function renderValue(value = "a long value") {
    return render(
        <TooltipProvider>
            <TruncatedCellValue value={value} />
        </TooltipProvider>,
    );
}

beforeEach(() => {
    scrollWidth = 0;
    clientWidth = 0;
    observerCallbacks = [];
    disconnect.mockReset();
    observe.mockReset();

    vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockImplementation(() => scrollWidth);
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(() => clientWidth);
    vi.stubGlobal("ResizeObserver", FakeResizeObserver);
});

afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
});

it("shows no tooltip when the value fits", async () => {
    renderValue();

    fireEvent.focus(screen.getByText("a long value"));

    await waitFor(() => expect(screen.getAllByText("a long value")).toHaveLength(1));
});

it("shows a tooltip with the full value when the value overflows", async () => {
    scrollWidth = 200;
    clientWidth = 100;

    renderValue();

    fireEvent.focus(screen.getByText("a long value"));

    await waitFor(() => expect(screen.getAllByText("a long value")).toHaveLength(2));
});

it("re-evaluates the overflow when the observed size changes", async () => {
    renderValue();

    expect(observe).toHaveBeenCalledTimes(1);

    scrollWidth = 200;
    clientWidth = 100;

    act(() => observerCallbacks[0]());

    fireEvent.focus(screen.getByText("a long value"));

    await waitFor(() => expect(screen.getAllByText("a long value")).toHaveLength(2));

    scrollWidth = 50;

    act(() => observerCallbacks[0]());

    await waitFor(() => expect(screen.getAllByText("a long value")).toHaveLength(1));
});

it("disconnects the observer on unmount", () => {
    const { unmount } = renderValue();

    unmount();

    expect(disconnect).toHaveBeenCalledTimes(1);
});

it("works without ResizeObserver", () => {
    vi.stubGlobal("ResizeObserver", undefined);

    scrollWidth = 200;
    clientWidth = 100;

    const { unmount } = renderValue();

    expect(observe).not.toHaveBeenCalled();
    expect(screen.getByText("a long value")).toBeInTheDocument();

    unmount();
});

it("keeps a double click on the tooltip from reaching the row", async () => {
    const onDoubleClick = vi.fn();

    scrollWidth = 200;
    clientWidth = 100;

    render(
        <TooltipProvider>
            <div onDoubleClick={onDoubleClick}>
                <TruncatedCellValue value="a long value" />
            </div>
        </TooltipProvider>,
    );

    fireEvent.focus(screen.getByText("a long value"));

    const tooltip = (await screen.findAllByText("a long value"))[1];

    fireEvent.doubleClick(tooltip);

    expect(onDoubleClick).not.toHaveBeenCalled();
});

it("is keyboard focusable only when the value overflows", () => {
    const { unmount } = renderValue();

    expect(screen.getByText("a long value")).not.toHaveAttribute("tabindex");

    unmount();

    scrollWidth = 200;
    clientWidth = 100;

    renderValue();

    expect(screen.getByText("a long value")).toHaveAttribute("tabindex", "0");
});
