// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import { ColumnFilterPanel } from "@components/DataTable/ColumnFilterPanel";

function makeColumn(options: string[], filterValue?: unknown) {
    const setFilterValue = vi.fn();

    return {
        column: {
            getFacetedUniqueValues: () => new Map(options.map((option, index) => [option, index + 1])),
            getFilterValue: () => filterValue,
            id: "col",
            setFilterValue,
        } as any,
        setFilterValue,
    };
}

it("searches beyond the first page of options", () => {
    const options = Array.from({ length: 450 }, (_, index) => `value-${String(index).padStart(3, "0")}`);
    const { column } = makeColumn(options);

    render(<ColumnFilterPanel column={column} kind="string" />);

    expect(screen.queryByText("value-449")).not.toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText("Search values"), { target: { value: "value-449" } });

    expect(screen.getByText("value-449")).toBeInTheDocument();
    expect(screen.queryByText("Load More")).not.toBeInTheDocument();
});

it("loads more options, truncates and toggles selections", () => {
    const options = [
        ...Array.from({ length: 250 }, (_, index) => `v-${String(index).padStart(3, "0")}`),
        "x".repeat(50),
    ];
    const { column, setFilterValue } = makeColumn(options, { mode: "values", values: ["v-000"] });

    render(<ColumnFilterPanel column={column} kind="string" />);

    fireEvent.click(screen.getByText("Load More"));
    fireEvent.click(screen.getAllByRole("checkbox")[1]);

    expect(setFilterValue).toHaveBeenCalledWith({ mode: "values", values: ["v-000", "v-001"] });

    fireEvent.click(screen.getAllByRole("checkbox")[0]);

    expect(setFilterValue).toHaveBeenCalledWith({ mode: "values", values: [] });
    expect(screen.getByText(`${"x".repeat(40)}…`)).toBeInTheDocument();

    fireEvent.click(screen.getByText("Clear Filter"));

    expect(setFilterValue).toHaveBeenCalledWith(undefined);
});

it("offers the empty value bucket as a selectable No value option", () => {
    const { column, setFilterValue } = makeColumn(["-", "alice"]);

    render(<ColumnFilterPanel column={column} kind="string" />);

    fireEvent.click(screen.getByRole("checkbox", { name: "No value" }));

    expect(setFilterValue).toHaveBeenCalledWith({ mode: "values", values: ["-"] });
    expect(screen.getByRole("checkbox", { name: "alice" })).toBeInTheDocument();
});

it("labels the search input for assistive technology", () => {
    const { column } = makeColumn(["alice"]);

    render(<ColumnFilterPanel column={column} kind="string" />);

    expect(screen.getByRole("textbox", { name: "Search values" })).toBeInTheDocument();
});

it("shows empty states", () => {
    const { column } = makeColumn([]);

    render(<ColumnFilterPanel column={column} kind="string" />);

    expect(screen.getByText("No values")).toBeInTheDocument();

    fireEvent.change(screen.getByPlaceholderText("Search values"), { target: { value: "zzz" } });

    expect(screen.getByText("No matches")).toBeInTheDocument();
});

it("parses date bounds as local time with To at the end of the day", () => {
    const { column, setFilterValue } = makeColumn([]);

    const { container } = render(<ColumnFilterPanel column={column} kind="date" />);
    const [fromInput, toInput] = Array.from(container.querySelectorAll("input"));

    fireEvent.change(fromInput, { target: { value: "2026-01-10" } });

    expect(setFilterValue).toHaveBeenLastCalledWith({
        from: new Date(2026, 0, 10).getTime(),
        mode: "dateRange",
        to: null,
    });

    fireEvent.change(toInput, { target: { value: "2026-01-12" } });

    expect(setFilterValue).toHaveBeenLastCalledWith({
        from: null,
        mode: "dateRange",
        to: new Date(2026, 0, 12, 23, 59, 59, 999).getTime(),
    });
});

it("displays stored date bounds in local time and clears them", () => {
    const from = new Date(2026, 0, 5, 22, 0).getTime();
    const to = new Date(2026, 0, 6, 23, 59, 59, 999).getTime();
    const { column, setFilterValue } = makeColumn([], { from, mode: "dateRange", to });

    const { container } = render(<ColumnFilterPanel column={column} kind="date" />);
    const [fromInput, toInput] = Array.from(container.querySelectorAll("input"));

    expect(fromInput).toHaveValue("2026-01-05");
    expect(toInput).toHaveValue("2026-01-06");

    fireEvent.change(toInput, { target: { value: "" } });

    expect(setFilterValue).toHaveBeenLastCalledWith({ from, mode: "dateRange", to: null });

    fireEvent.click(screen.getByText("Clear Filter"));

    expect(setFilterValue).toHaveBeenLastCalledWith(undefined);
});

it("lists numeric and missing values in numeric order and searches them", () => {
    const setFilterValue = vi.fn();
    const column = {
        getFacetedUniqueValues: () =>
            new Map<unknown, number>([
                [30, 2],
                [null, 1],
                [4, 1],
            ]),
        getFilterValue: () => undefined,
        id: "age",
        setFilterValue,
    } as any;

    render(<ColumnFilterPanel column={column} kind="number" />);

    expect(screen.getAllByRole("checkbox")).toHaveLength(3);
    expect(screen.getByText("No value")).toBeInTheDocument();
    expect(Array.from(document.querySelectorAll("label")).map((label) => label.textContent)).toEqual([
        "No value",
        "4",
        "30",
    ]);

    fireEvent.change(screen.getByPlaceholderText("Search values"), { target: { value: "3" } });
    fireEvent.click(screen.getByRole("checkbox"));

    expect(setFilterValue).toHaveBeenCalledWith({ mode: "values", values: ["30"] });
});
