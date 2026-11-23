// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import { Combobox } from "@components/UI/Combobox";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: Record<string, unknown>) => `«${key}${opts ? `|${JSON.stringify(opts)}` : ""}»`,
    }),
}));

it("tags the remove label and the empty text", async () => {
    render(<Combobox id="cb" onChange={vi.fn()} options={[]} value={["Alpha"]} />);

    expect(screen.getByLabelText('«Remove {{item}}|{"item":"Alpha"}»')).toBeInTheDocument();

    const input = document.getElementById("cb")!;

    fireEvent.focus(input);
    fireEvent.pointerDown(input);
    fireEvent.mouseDown(input);
    fireEvent.click(input);

    expect(await screen.findByText("«No options»")).toBeInTheDocument();
});
