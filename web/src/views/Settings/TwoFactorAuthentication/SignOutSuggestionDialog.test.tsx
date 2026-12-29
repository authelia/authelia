// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import SignOutSuggestionDialog from "@views/Settings/TwoFactorAuthentication/SignOutSuggestionDialog";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    search: {} as Record<string, string>,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@hooks/QueryParam", () => ({
    usePortalSearch: () => mocks.search,
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mocks.navigate,
}));

beforeEach(() => {
    vi.clearAllMocks();
    mocks.search = {};
});

it("renders nothing when closed", () => {
    render(<SignOutSuggestionDialog open={false} setClosed={vi.fn()} />);

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

it("only closes when dismissed", () => {
    const setClosed = vi.fn();

    render(<SignOutSuggestionDialog open setClosed={setClosed} />);
    fireEvent.click(screen.getByRole("button", { name: "Not Now" }));

    expect(setClosed).toHaveBeenCalledOnce();
    expect(mocks.navigate).not.toHaveBeenCalled();
});

it("continues in the security settings and keeps the flow the user is in", () => {
    const setClosed = vi.fn();
    mocks.search = { rd: "https://app.example.com" };

    render(<SignOutSuggestionDialog open setClosed={setClosed} />);
    fireEvent.click(screen.getByRole("button", { name: "Sign Out Other Sessions" }));

    expect(setClosed).toHaveBeenCalledOnce();
    expect(mocks.navigate).toHaveBeenCalledWith("/settings/security", true, true, true, {
        rd: "https://app.example.com",
        sign_out: "true",
    });
});
