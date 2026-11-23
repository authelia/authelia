// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import { Pagination } from "@components/UI/Pagination";
import { untagged } from "@utils/TaggedTranslation";

vi.mock("react-i18next", async () => {
    const { tagged } = await import("@utils/TaggedTranslation");

    return { useTranslation: () => ({ t: tagged }) };
});

it("tags every user visible string", () => {
    const { container } = render(
        <Pagination onPageChange={vi.fn()} onPageSizeChange={vi.fn()} page={2} pageSize={25} total={120} />,
    );

    fireEvent.click(screen.getByRole("button", { name: /size/ }));

    expect(untagged(document.body.textContent ?? "")).toBe("");
    expect(document.body.textContent).toContain('⟦{{start}}-{{end}} of {{total}}|{"end":50,"start":26,"total":120}⟧');
    expect(document.body.textContent).toContain('⟦{{size}} / page|{"size":25}⟧');

    for (const el of container.querySelectorAll("[aria-label]")) {
        expect(el.getAttribute("aria-label")).toMatch(/^⟦.*⟧$/);
    }

    expect(screen.getByRole("button", { name: "⟦Previous page⟧" })).toHaveAttribute("aria-label", "⟦Previous page⟧");
    expect(screen.getByRole("button", { name: "⟦Next page⟧" })).toHaveAttribute("aria-label", "⟦Next page⟧");
});
