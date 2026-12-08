// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { postNewGroup } from "@services/GroupManagement";
import { mockQueryResult } from "@utils/Testing";
import NewGroupDialog from "@views/Settings/UserManagement/NewGroupDialog";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string, opts?: any) => (opts?.item ? `${key}:${opts.item}` : key) }),
}));

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createSuccessNotification: mockCreateSuccess,
    }),
}));

vi.mock("@services/GroupManagement", () => ({
    postNewGroup: vi.fn(),
}));

vi.mock("@hooks/UserManagement", () => ({
    useUserManagementAttributeMetadataGET: vi.fn(),
}));

const onClose = vi.fn();
const onSuccess = vi.fn();
const refetch = vi.fn();

const groupRule = {
    max_length: 100,
    min_length: 1,
    pattern: "^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$",
};

const mockMetadata = (rule: typeof groupRule | undefined) => {
    vi.mocked(useUserManagementAttributeMetadataGET).mockReturnValue(
        mockQueryResult(rule ? { group_rule: rule, required_attributes: [], supported_attributes: {} } : undefined, {
            refetch,
        }),
    );
};

const name = () => document.getElementById("new-group-name") as HTMLInputElement;
const submit = () => document.getElementById("new-group-submit") as HTMLButtonElement;
const cancel = () => document.getElementById("new-group-cancel") as HTMLButtonElement;

beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(postNewGroup).mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    onClose.mockReset();
    onSuccess.mockReset();
    refetch.mockReset();
    mockMetadata(groupRule);
});

afterEach(() => {
    vi.restoreAllMocks();
});

it("renders the title and the group name field", () => {
    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("New {{item}}:Group")).toBeInTheDocument();
    expect(name()).toBeInTheDocument();
    expect(name()).toBeRequired();
});

it("keeps save disabled until the name is changed", () => {
    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(submit()).toBeDisabled();

    fireEvent.change(name(), { target: { value: "dev" } });
    expect(submit()).toBeEnabled();

    fireEvent.change(name(), { target: { value: "" } });
    expect(submit()).toBeDisabled();
});

it("creates the group, notifies and closes on success", async () => {
    vi.mocked(postNewGroup).mockResolvedValue(undefined);

    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "dev" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(postNewGroup).toHaveBeenCalledWith({ name: "dev" });
    expect(mockCreateSuccess).toHaveBeenCalledWith("Group created successfully.");
    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("notifies an error and keeps the dialog open on failure", async () => {
    vi.mocked(postNewGroup).mockRejectedValue(new Error("boom"));

    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "dev" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(mockCreateError).toHaveBeenCalledWith("Error creating group");
    expect(onClose).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(name().value).toBe("dev");
});

it("closes without creating when cancel is clicked", () => {
    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "dev" } });
    fireEvent.click(cancel());

    expect(postNewGroup).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
});

it("requests metadata once", () => {
    mockMetadata(undefined);

    const { rerender } = render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);

    mockMetadata(groupRule);
    rerender(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);
    expect(refetch).not.toHaveBeenCalled();
});

it("ignores a second submit while pending", async () => {
    let finish: () => void = () => undefined;
    vi.mocked(postNewGroup).mockImplementation(() => new Promise<void>((resolve) => (finish = resolve)) as any);

    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "dev" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(postNewGroup).toHaveBeenCalledOnce();
    expect(submit()).toBeDisabled();
    expect(cancel()).toBeDisabled();

    await act(async () => {
        fireEvent.submit(submit().closest("form") as HTMLFormElement);
    });

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(postNewGroup).toHaveBeenCalledOnce();
    expect(onClose).not.toHaveBeenCalled();

    await act(async () => {
        finish();
    });

    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("closes when Escape is pressed", () => {
    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    expect(onClose).toHaveBeenCalledOnce();
});

it("fetches the group rule when opened and not when closed", () => {
    const { rerender } = render(<NewGroupDialog open={false} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(false);

    rerender(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);
});

it("rejects an invalid group name without calling the API", async () => {
    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "not a valid group!" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(
        await screen.findByText(
            "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
        ),
    ).toBeInTheDocument();
    expect(postNewGroup).not.toHaveBeenCalled();
});

it("accepts a group name with an inner space", async () => {
    vi.mocked(postNewGroup).mockResolvedValue(undefined);

    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "dev team" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(postNewGroup).toHaveBeenCalledWith({ name: "dev team" });
});

for (const value of [" dev", "dev "]) {
    it(`rejects a leading or trailing space in "${value}"`, async () => {
        render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

        fireEvent.change(name(), { target: { value } });

        await act(async () => {
            fireEvent.click(submit());
        });

        expect(
            await screen.findByText(
                "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
            ),
        ).toBeInTheDocument();
        expect(postNewGroup).not.toHaveBeenCalled();
    });
}

it("leaves validation to the server when no group rule was served", async () => {
    mockMetadata(undefined);
    vi.mocked(postNewGroup).mockResolvedValue(undefined);

    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: " odd name!" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(postNewGroup).toHaveBeenCalledWith({ name: " odd name!" });
});

it("resets the form when reopened after closing", () => {
    const { rerender } = render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(name(), { target: { value: "dev" } });

    rerender(<NewGroupDialog open={false} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(name().value).toBe("");
    expect(submit()).toBeDisabled();
});

const failureCodeCases = [
    {
        code: "group_name_invalid",
        expected:
            "The group name must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters",
        name: "shows the translated message for group_name_invalid",
        status: 400,
    },
    {
        code: "group_already_exists",
        expected: "Group already exists",
        name: "shows the translated message for group_already_exists",
        status: 409,
    },
];

describe("group creation failures", () => {
    for (const tc of failureCodeCases) {
        it(tc.name, async () => {
            vi.mocked(postNewGroup).mockRejectedValue(
                new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                    data: { code: tc.code, message: "raw", status: "KO" },
                    status: tc.status,
                } as AxiosResponse),
            );

            render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

            fireEvent.change(name(), { target: { value: "dev" } });

            await act(async () => {
                fireEvent.click(submit());
            });

            expect(mockCreateError).toHaveBeenCalledWith(tc.expected);
            expect(onClose).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();
        });
    }
});

it("validates only on submit, then again on every change", async () => {
    render(<NewGroupDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    const message =
        "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.";

    fireEvent.change(name(), { target: { value: "bad!" } });
    fireEvent.blur(name());

    expect(screen.queryByText(message)).not.toBeInTheDocument();

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(screen.getByText(message)).toBeInTheDocument();

    fireEvent.change(name(), { target: { value: "good" } });

    expect(screen.queryByText(message)).not.toBeInTheDocument();

    fireEvent.change(name(), { target: { value: "" } });

    expect(screen.getByText("Group name is required")).toBeInTheDocument();
    expect(postNewGroup).not.toHaveBeenCalled();
});
