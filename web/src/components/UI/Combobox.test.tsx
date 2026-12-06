import { useState } from "react";

import { fireEvent, render, screen } from "@testing-library/react";

import { Combobox } from "@components/UI/Combobox";

const options = ["Alpha", "Beta", "Gamma"];

function ControlledCombobox({
    freeSolo,
    initial = [],
    onChange,
}: {
    freeSolo?: boolean;
    initial?: string[];
    onChange: (value: string[]) => void;
}) {
    const [value, setValue] = useState<string[]>(initial);
    return (
        <Combobox
            freeSolo={freeSolo}
            id="my-combobox"
            onChange={(next) => {
                setValue(next);
                onChange(next);
            }}
            options={options}
            value={value}
        />
    );
}

it("renders with the combobox data-slot and merges a passed className", () => {
    const { container } = render(
        <Combobox className="custom-combobox" id="cb" onChange={vi.fn()} options={options} value={[]} />,
    );
    const el = container.querySelector('[data-slot="combobox"]');
    expect(el).toBeInTheDocument();
    expect(el).toHaveClass("custom-combobox");
});

it("exposes the input with the given id and combobox role", () => {
    render(<Combobox id="my-combobox" onChange={vi.fn()} options={options} value={[]} />);
    const input = document.getElementById("my-combobox");
    expect(input).not.toBeNull();
    expect(input).toHaveAttribute("role", "combobox");
});

it("renders selected values as badges", () => {
    render(<Combobox id="cb" onChange={vi.fn()} options={options} value={["Alpha"]} />);
    const badge = screen.getByText("Alpha").closest('[data-slot="combobox-badge"]');
    expect(badge).toBeInTheDocument();
});

it("selecting an option calls onChange with the updated array", async () => {
    const onChange = vi.fn();
    render(<ControlledCombobox onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.focus(input);
    fireEvent.pointerDown(input);
    fireEvent.mouseDown(input);
    fireEvent.click(input);
    fireEvent.change(input, { target: { value: "Beta" } });

    const option = await screen.findByText("Beta");
    fireEvent.click(option);

    expect(onChange).toHaveBeenCalledWith(["Beta"]);
});

it("removing a badge removes that value", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox initial={["Alpha", "Beta"]} onChange={onChange} />);

    fireEvent.click(screen.getByLabelText("Remove Alpha"));

    expect(onChange).toHaveBeenCalledWith(["Beta"]);
});

it("freeSolo: pressing Enter on typed text adds it to the array", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "Custom Value" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onChange).toHaveBeenCalledWith(["Custom Value"]);
});

it("freeSolo: pressing comma on typed text adds it to the array", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "Another" } });
    fireEvent.keyDown(input, { key: "," });

    expect(onChange).toHaveBeenCalledWith(["Another"]);
});

it("without freeSolo, pressing Enter on typed text does not add it", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "Not An Option" } });
    fireEvent.keyDown(input, { key: "Enter" });

    expect(onChange).not.toHaveBeenCalled();
});

it("freeSolo: blurring with pending text commits it", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "  Pending  " } });
    fireEvent.blur(input);

    expect(onChange).toHaveBeenCalledWith(["Pending"]);
    expect(input).toHaveValue("");
});

it("freeSolo: blurring without pending text does nothing", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "   " } });
    fireEvent.blur(input);

    expect(onChange).not.toHaveBeenCalled();
});

it("without freeSolo, blurring does not commit typed text", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "Typed" } });
    fireEvent.blur(input);

    expect(onChange).not.toHaveBeenCalled();
});

it("freeSolo: pasting comma and line break separated text adds each unique item", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo initial={["one"]} onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.paste(input, { clipboardData: { getData: () => "one, two,\nthree\r\n two,,  " } });

    expect(onChange).toHaveBeenCalledWith(["one", "two", "three"]);
});

it("freeSolo: pasting only existing items changes nothing", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo initial={["one"]} onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.paste(input, { clipboardData: { getData: () => "one,\n" } });

    expect(onChange).not.toHaveBeenCalled();
});

it("freeSolo: pasting text without separators is left to the browser", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    const notPrevented = fireEvent.paste(input, { clipboardData: { getData: () => "plain" } });

    expect(notPrevented).toBe(true);
    expect(onChange).not.toHaveBeenCalled();
});

it("without freeSolo, pasting separated text is left to the browser", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    const notPrevented = fireEvent.paste(input, { clipboardData: { getData: () => "a,b" } });

    expect(notPrevented).toBe(true);
    expect(onChange).not.toHaveBeenCalled();
});

it.each([true, false])("freeSolo=%s: Backspace on empty input removes the last value", (freeSolo) => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo={freeSolo} initial={["Alpha", "Beta"]} onChange={onChange} />);

    fireEvent.keyDown(document.getElementById("my-combobox")!, { key: "Backspace" });

    expect(onChange).toHaveBeenCalledWith(["Alpha"]);
});

it.each([true, false])("freeSolo=%s: Backspace with typed text or no values removes nothing", (freeSolo) => {
    const onChange = vi.fn();
    const { unmount } = render(<ControlledCombobox freeSolo={freeSolo} initial={["Alpha"]} onChange={onChange} />);
    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: "x" } });
    fireEvent.keyDown(input, { key: "Backspace" });
    unmount();

    render(<ControlledCombobox freeSolo={freeSolo} onChange={onChange} />);
    fireEvent.keyDown(document.getElementById("my-combobox")!, { key: "Backspace" });

    expect(onChange).not.toHaveBeenCalled();
});

it("freeSolo: Enter and comma with only whitespace typed do nothing", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    fireEvent.change(input, { target: { value: " " } });
    fireEvent.keyDown(input, { key: "Enter" });
    fireEvent.keyDown(input, { key: "," });

    expect(onChange).not.toHaveBeenCalled();
});

it("freeSolo: Enter on typed text is kept from submitting the form and Enter on empty text is not", () => {
    render(<ControlledCombobox freeSolo onChange={vi.fn()} />);

    const input = document.getElementById("my-combobox")!;

    fireEvent.change(input, { target: { value: "Typed" } });

    expect(fireEvent.keyDown(input, { key: "Enter" })).toBe(false);
    expect(fireEvent.keyDown(input, { key: "Enter" })).toBe(true);
});

it("freeSolo: comma is kept from being typed when there is no text to add", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;

    expect(fireEvent.keyDown(input, { key: "," })).toBe(false);

    fireEvent.change(input, { target: { value: " " } });

    expect(fireEvent.keyDown(input, { key: "," })).toBe(false);

    fireEvent.blur(input);

    expect(onChange).not.toHaveBeenCalled();
});

it("freeSolo: Enter and comma during IME composition do not commit the typed text", () => {
    const testCases = [
        { event: { isComposing: true, key: "Enter" }, name: "Enter while composing" },
        { event: { isComposing: true, key: "," }, name: "comma while composing" },
        { event: { key: "Enter", keyCode: 229 }, name: "Enter with the composition key code" },
    ];

    for (const tc of testCases) {
        const onChange = vi.fn();
        const { unmount } = render(<ControlledCombobox freeSolo onChange={onChange} />);

        const input = document.getElementById("my-combobox")!;

        fireEvent.change(input, { target: { value: "Typed" } });

        expect(fireEvent.keyDown(input, tc.event), tc.name).toBe(true);
        expect(onChange, tc.name).not.toHaveBeenCalled();
        expect(input, tc.name).toHaveValue("Typed");

        unmount();
    }
});

it("freeSolo: pressing a badge remove button keeps focus in the input and the pending text", () => {
    const onChange = vi.fn();
    render(<ControlledCombobox freeSolo initial={["Alpha"]} onChange={onChange} />);

    const input = document.getElementById("my-combobox")!;
    const remove = screen.getByLabelText("Remove Alpha");

    input.focus();
    fireEvent.change(input, { target: { value: "Pending" } });

    expect(remove).not.toHaveAttribute("tabindex");
    expect(fireEvent.mouseDown(remove)).toBe(false);

    fireEvent.click(remove);

    expect(onChange).toHaveBeenCalledExactlyOnceWith([]);
    expect(input).toHaveValue("Pending");

    fireEvent.blur(input);

    expect(onChange).toHaveBeenLastCalledWith(["Pending"]);
});

it("freeSolo: moving focus elsewhere still commits the pending text", () => {
    const onChange = vi.fn();
    render(
        <>
            <ControlledCombobox freeSolo onChange={onChange} />
            <button type="button">Save</button>
        </>,
    );

    const input = document.getElementById("my-combobox")!;

    fireEvent.change(input, { target: { value: "Pending" } });
    fireEvent.blur(input, { relatedTarget: screen.getByText("Save") });

    expect(onChange).toHaveBeenCalledWith(["Pending"]);
});
