// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen } from "@testing-library/react";

import RedirectAfterEnrollmentDialog from "@views/Settings/TwoFactorAuthentication/RedirectAfterEnrollmentDialog";

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    redirectionURL: null as null | string,
}));

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@hooks/QueryParam", () => ({
    useQueryParam: () => mocks.redirectionURL,
}));

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: () => mocks.navigate,
}));

beforeEach(() => {
    mocks.navigate.mockReset();
    mocks.redirectionURL = "https://secure.example.com/secret.html";
});

it("renders nothing without a redirection url", () => {
    mocks.redirectionURL = null;

    render(<RedirectAfterEnrollmentDialog open={true} setClosed={vi.fn()} />);

    expect(screen.queryByText("Continue")).not.toBeInTheDocument();
});

it("renders nothing when closed", () => {
    render(<RedirectAfterEnrollmentDialog open={false} setClosed={vi.fn()} />);

    expect(screen.queryByText("Continue")).not.toBeInTheDocument();
});

it("returns the user to the portal to finish authenticating on continue", () => {
    const setClosed = vi.fn();

    render(<RedirectAfterEnrollmentDialog open={true} setClosed={setClosed} />);

    expect(screen.getByText("https://secure.example.com/secret.html")).toBeInTheDocument();

    fireEvent.click(screen.getByText("Continue"));

    expect(setClosed).toHaveBeenCalledTimes(1);
    expect(mocks.navigate).toHaveBeenCalledTimes(1);
    expect(mocks.navigate).toHaveBeenCalledWith("/");
});

it("stays on the settings page when staying here", () => {
    const setClosed = vi.fn();

    render(<RedirectAfterEnrollmentDialog open={true} setClosed={setClosed} />);

    fireEvent.click(screen.getByText("Stay Here"));

    expect(setClosed).toHaveBeenCalledTimes(1);
    expect(mocks.navigate).not.toHaveBeenCalled();
});
