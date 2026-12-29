// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { render, screen } from "@testing-library/react";

import DecisionFormAccess from "@views/ConsentPortal/OpenIDConnect/DecisionFormAccess";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, options?: { duration?: string }) => key.replace("{{duration}}", options?.duration ?? ""),
    }),
}));

vi.mock("@utils/Duration", () => ({
    formatDuration: (seconds: number) => `${seconds}s`,
}));

it.each([
    ["offline", 7776000, "It can keep this access for up to 7776000s, even after you sign out"],
    ["offline", undefined, "It can keep this access until it is revoked, even after you sign out"],
    ["online", 3600, "It can keep this access while you are signed in, and for up to 3600s afterwards"],
    ["token", 3600, "It can keep this access for up to 3600s"],
] as const)("describes %s access with a lifespan of %s", (mode, lifespan, expected) => {
    render(<DecisionFormAccess mode={mode} lifespan={lifespan} />);

    expect(screen.getByText(expected)).toBeInTheDocument();
});

it("renders nothing without an access mode", () => {
    const { container } = render(<DecisionFormAccess />);

    expect(container).toBeEmptyDOMElement();
});
