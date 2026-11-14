// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { fireEvent, render, screen, waitFor } from "@testing-library/react";

import AppBarItemAccountSettings from "@components/AppBarItemAccountSettings";
import { useFlowPresent } from "@hooks/Flow";

const mockNavigate = vi.fn();
const mockDoSignOut = vi.fn();

vi.mock("@hooks/RouterNavigate", () => ({
    useRouterNavigate: vi.fn(() => mockNavigate),
}));

vi.mock("@hooks/SignOut", () => ({
    useSignOut: vi.fn(() => mockDoSignOut),
}));

vi.mock("@hooks/Flow", () => ({
    useFlowPresent: vi.fn(),
}));

const mockUserInfo = {
    display_name: "john",
    emails: ["john@example.com"],
    has_duo: false,
    has_mobile_app: false,
    has_totp: false,
    has_webauthn: false,
    method: 1,
};

const openDropdown = (button: HTMLElement) => {
    fireEvent.click(button, { button: 0 });
};

it("renders without crashing", () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
});

it("does not render when no userinfo", () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    const { container } = render(<AppBarItemAccountSettings />);
    expect(container).toBeEmptyDOMElement();
});

it("renders avatar with first letter of display name", () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    expect(screen.getByText("J")).toBeInTheDocument();
});

it("opens menu on button click", () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    const button = screen.getByRole("button");
    openDropdown(button);
    expect(screen.getByText("Settings")).toBeInTheDocument();
    expect(screen.getByText("Logout")).toBeInTheDocument();
});

it("only offers to sign out when the settings are hidden", async () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} hideSettings />);
    openDropdown(screen.getByRole("button"));
    expect(screen.queryByText("Settings")).not.toBeInTheDocument();
    fireEvent.click(screen.getByText("Logout"));
    await waitFor(() => expect(mockDoSignOut).toHaveBeenCalledWith(false));
});

it("renders switch user menu item when flow present", () => {
    vi.mocked(useFlowPresent).mockReturnValue(true);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    const button = screen.getByRole("button");
    openDropdown(button);
    expect(screen.getByText("Switch User")).toBeInTheDocument();
});

it("does not render switch user menu item when flow not present", () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    const button = screen.getByRole("button");
    openDropdown(button);
    expect(screen.queryByText("Switch User")).not.toBeInTheDocument();
});

it("navigates to settings on settings click", async () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    const button = screen.getByRole("button");
    openDropdown(button);
    const settingsItem = screen.getByText("Settings");
    fireEvent.click(settingsItem);
    await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith("/settings"));
});

it("logs out on logout click", async () => {
    vi.mocked(useFlowPresent).mockReturnValue(false);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    const button = screen.getByRole("button");
    openDropdown(button);
    const logoutItem = screen.getByText("Logout");
    fireEvent.click(logoutItem);
    await waitFor(() => expect(mockDoSignOut).toHaveBeenCalledWith(false));
});

it("switches user on switch user click", async () => {
    vi.mocked(useFlowPresent).mockReturnValue(true);
    render(<AppBarItemAccountSettings userInfo={mockUserInfo} />);
    const button = screen.getByRole("button");
    openDropdown(button);
    const switchItem = screen.getByText("Switch User");
    fireEvent.click(switchItem);
    await waitFor(() => expect(mockDoSignOut).toHaveBeenCalledWith(true));
});
