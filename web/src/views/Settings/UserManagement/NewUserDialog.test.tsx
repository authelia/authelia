// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { useAllGroupsGET } from "@hooks/GroupManagement";
import { useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { setAdminElevationHandler } from "@services/AdminSessionElevation";
import { PostWithWarning } from "@services/Client";
import { getAllGroups } from "@services/GroupManagement";
import { ServiceError } from "@services/ServiceError";
import { getUserAttributeMetadata, postNewUser } from "@services/UserManagement";
import { createQueryWrapper } from "@utils/Testing";
import NewUserDialog from "@views/Settings/UserManagement/NewUserDialog";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: any) => opts?.defaultValue ?? (opts?.item ? `${key}:${opts.item}` : key),
    }),
}));

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();
const mockCreateWarn = vi.fn();
const mockCreateInfo = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createInfoNotification: mockCreateInfo,
        createSuccessNotification: mockCreateSuccess,
        createWarnNotification: mockCreateWarn,
    }),
}));

const mocks = vi.hoisted(() => ({
    groups: undefined as string[] | undefined,
    groupsError: null as Error | null,
    groupsLoading: false,
    metadata: undefined as any,
    metadataError: null as Error | null,
    metadataLoading: false,
    realQueries: false,
}));

vi.mock("@hooks/UserManagement", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@hooks/UserManagement")>();
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useUserManagementAttributeMetadataGET: vi.fn((enabled?: boolean) =>
            mocks.realQueries
                ? actual.useUserManagementAttributeMetadataGET(enabled)
                : mockQueryResult(mocks.metadata, { error: mocks.metadataError, isFetching: mocks.metadataLoading }),
        ),
    };
});

vi.mock("@hooks/GroupManagement", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@hooks/GroupManagement")>();
    const { mockQueryResult } = await import("@utils/Testing");

    return {
        useAllGroupsGET: vi.fn((enabled?: boolean) =>
            mocks.realQueries
                ? actual.useAllGroupsGET(enabled)
                : mockQueryResult(mocks.groups, { error: mocks.groupsError, isFetching: mocks.groupsLoading }),
        ),
    };
});

vi.mock("@services/GroupManagement", () => ({
    getAllGroups: vi.fn(),
}));

vi.mock("@services/UserManagement", () => ({
    getUserAttributeMetadata: vi.fn(),
    postNewUser: vi.fn(),
}));

vi.mock("@services/Client", () => ({
    PostWithWarning: vi.fn(),
}));

vi.mock("@utils/GeneratePassword", () => ({
    generateRandomPassword: vi.fn(() => "Gen3rated!Pass"),
}));

// The backend already prefixes extra (non-standard) attribute names with "extra." in
// `supported_attributes` (see FileUserManagement.GetSupportedAttributes), so the fixture keys
// below mirror that shape for every attribute that isn't a real, named schema field.
const ldapMetadata = {
    group_rule: {
        max_length: 100,
        min_length: 1,
        pattern: "^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$",
    },
    required_attributes: ["username", "password"],
    supported_attributes: {
        birthdate: { type: "date" },
        display_name: { type: "text" },
        // extra (non-standard) attribute exercising the single, non-multiple email path
        "extra.backup_email": { type: "email" },
        "extra.custom_field": { type: "text" },
        // extra attribute with a name distinct from "birthdate" so it exercises the generic
        // type-based date dispatch rather than the name-based special-casing "birthdate" gets
        "extra.hire_date": { type: "date" },
        "extra.login_count": { type: "number" },
        "extra.newsletter": { type: "checkbox" },
        groups: { multiple: true, type: "groups" },
        last_logged_in: { type: "text" },
        locality: { type: "text" },
        mail: { multiple: true, type: "email" },
        password: { type: "password" },
        phone_number: { type: "tel" },
        username: { type: "text" },
        website: { type: "url" },
    },
    username_rule: {
        email_pattern: "^[a-zA-Z0-9+._~!#$%&'*/=?^{|}-]+@[a-zA-Z0-9-.]+\\.[a-zA-Z0-9-]+$",
        max_length: 100,
        min_length: 1,
        pattern: "^[a-zA-Z0-9._-]{1,100}$",
    },
};

const onClose = vi.fn();
const onSuccess = vi.fn();

const byId = (id: string) => document.getElementById(id) as HTMLInputElement;
const submit = () => byId("new-user-submit") as unknown as HTMLButtonElement;
const form = () => submit().closest("form") as HTMLFormElement;
const pressEscape = () => fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(postNewUser).mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    mockCreateWarn.mockReset();
    mockCreateInfo.mockReset();
    onClose.mockReset();
    onSuccess.mockReset();
    mocks.groups = ["admins", "dev"];
    mocks.groupsError = null;
    mocks.groupsLoading = false;
    mocks.metadata = ldapMetadata;
    mocks.metadataError = null;
    mocks.metadataLoading = false;
    mocks.realQueries = false;
    vi.mocked(getAllGroups).mockReset();
    vi.mocked(getUserAttributeMetadata).mockReset();
    vi.mocked(useAllGroupsGET).mockClear();
    vi.mocked(useUserManagementAttributeMetadataGET).mockClear();
});

afterEach(() => {
    setAdminElevationHandler(undefined);
    vi.restoreAllMocks();
});

it("fetches the attribute metadata and the groups when opened", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);
    expect(useAllGroupsGET).toHaveBeenLastCalledWith(true);
});

it("does not request groups when the groups field type is text", () => {
    mocks.metadata = {
        ...ldapMetadata,
        supported_attributes: { ...ldapMetadata.supported_attributes, groups: { multiple: true, type: "text" } },
    };

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);
    expect(useAllGroupsGET).toHaveBeenLastCalledWith(false);
});

it("requests metadata once", async () => {
    mocks.realQueries = true;
    vi.mocked(getUserAttributeMetadata).mockResolvedValue(mocks.metadata);
    vi.mocked(getAllGroups).mockResolvedValue(["admins", "dev"]);

    const wrapper = createQueryWrapper();
    const { rerender } = render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />, { wrapper });

    expect(getUserAttributeMetadata).toHaveBeenCalledOnce();
    expect(getAllGroups).not.toHaveBeenCalled();

    await waitFor(() => expect(getAllGroups).toHaveBeenCalledOnce());

    rerender(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(getUserAttributeMetadata).toHaveBeenCalledOnce();
    expect(getAllGroups).toHaveBeenCalledOnce();

    rerender(<NewUserDialog open={false} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    await waitFor(() => expect(getUserAttributeMetadata).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(getAllGroups).toHaveBeenCalledTimes(2));
});

it("clears entered values when closed and reopened", () => {
    const { rerender } = render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });

    rerender(<NewUserDialog open={false} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(byId("new-user-username").value).toBe("");
    expect(screen.getByText("Show Additional Fields")).toBeInTheDocument();
    expect(submit()).toBeDisabled();
});

it("ignores a second submit while pending", async () => {
    let finish: (_value: { warning?: string }) => void = () => undefined;
    vi.mocked(postNewUser).mockImplementation(() => new Promise((resolve) => (finish = resolve)) as any);

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(postNewUser).toHaveBeenCalledOnce());
    expect(submit()).toBeDisabled();
    expect(byId("new-user-cancel")).toBeDisabled();
    expect(byId("new-user-password")).toBeDisabled();
    expect(byId("new-user-generate-password")).toBeDisabled();
    expect(byId("new-user-username")).toBeDisabled();

    await act(async () => {
        fireEvent.submit(form());
    });

    pressEscape();

    expect(postNewUser).toHaveBeenCalledOnce();
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.queryByText("Unsaved Changes")).not.toBeInTheDocument();

    await act(async () => {
        finish({});
    });

    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(onSuccess).toHaveBeenCalledOnce();
    expect(postNewUser).toHaveBeenCalledOnce();
});

it("does not fetch anything while closed", () => {
    render(<NewUserDialog open={false} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(false);
    expect(useAllGroupsGET).toHaveBeenLastCalledWith(false);
    expect(screen.queryByText("New {{item}}:User")).not.toBeInTheDocument();
});

it("renders the basic fields and hides the additional ones behind a toggle", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("New {{item}}:User")).toBeInTheDocument();
    expect(byId("new-user-username")).toBeInTheDocument();
    expect(byId("new-user-mail")).toBeInTheDocument();
    expect(byId("new-user-password")).toBeInTheDocument();
    expect(byId("new-user-groups")).toBeInTheDocument();
    expect(byId("new-user-display_name")).toBeNull();
    expect(byId("new-user-birthdate")).toBeNull();
    expect(byId("new-user-extra-custom_field")).toBeNull();
    expect(byId("new-user-last_logged_in")).toBeNull();

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("new-user-display_name")).toBeInTheDocument();
    expect(byId("new-user-birthdate")).toHaveAttribute("type", "date");
    expect(byId("new-user-extra-custom_field")).toBeInTheDocument();
    expect(byId("new-user-last_logged_in")).toBeNull();
    expect(screen.getByText("Hide Additional Fields")).toBeInTheDocument();

    fireEvent.click(screen.getByText("Hide Additional Fields"));

    expect(byId("new-user-display_name")).toBeNull();
});

it("keeps save disabled until the form is dirty", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(submit()).toBeDisabled();

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });

    expect(submit()).toBeEnabled();
});

it("fills the password field with a generated password", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(byId("new-user-generate-password"));

    expect(byId("new-user-password").value).toBe("Gen3rated!Pass");
    expect(submit()).toBeEnabled();
});

it("hides a generated password again when the dialog is reopened", () => {
    const { rerender } = render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(byId("new-user-generate-password"));

    expect(byId("new-user-password")).toHaveAttribute("type", "text");

    rerender(<NewUserDialog open={false} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(byId("new-user-password")).toHaveAttribute("type", "password");
});

it("submits the user with extra attributes lifted into the extra object", async () => {
    vi.mocked(postNewUser).mockResolvedValue({});

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("new-user-display_name"), { target: { value: "Jane" } });
    fireEvent.change(byId("new-user-extra-custom_field"), { target: { value: "x" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(postNewUser).toHaveBeenCalledOnce());

    const body = vi.mocked(postNewUser).mock.calls[0][0];
    expect(body).toMatchObject({
        display_name: "Jane",
        extra: { custom_field: "x" },
        password: "secret",
        username: "jane",
    });
    expect(body).not.toHaveProperty("custom_field");

    expect(mockCreateSuccess).toHaveBeenCalledWith("User created successfully.");
    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("submits address fields under address", async () => {
    vi.mocked(postNewUser).mockResolvedValue({});

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("new-user-address-locality"), { target: { value: "Paris" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(postNewUser).toHaveBeenCalledOnce());

    const body = vi.mocked(postNewUser).mock.calls[0][0];

    expect(body.address).toEqual({ locality: "Paris" });
    expect(body).not.toHaveProperty("locality");
});

it("submits the correct JS type for every additional field type", async () => {
    vi.mocked(postNewUser).mockResolvedValue({});

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByText("Show Additional Fields"));

    fireEvent.change(byId("new-user-birthdate"), { target: { value: "1990-01-01" } });
    fireEvent.change(byId("new-user-phone_number"), { target: { value: "+15551234567" } });
    fireEvent.change(byId("new-user-website"), { target: { value: "https://example.com" } });
    fireEvent.change(byId("new-user-extra-hire_date"), { target: { value: "2024-05-01" } });
    fireEvent.click(byId("new-user-extra-newsletter"));
    fireEvent.change(byId("new-user-extra-login_count"), { target: { value: "42" } });
    fireEvent.change(byId("new-user-extra-backup_email"), { target: { value: "me@example.com" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(postNewUser).toHaveBeenCalledOnce());

    const body = vi.mocked(postNewUser).mock.calls[0][0];

    expect(body).toMatchObject({
        birthdate: "1990-01-01",
        phone_number: "+15551234567",
        username: "jane",
        website: "https://example.com",
    });
    expect(body.extra).toMatchObject({
        backup_email: "me@example.com",
        hire_date: "2024-05-01",
        login_count: 42,
        newsletter: true,
    });
    expect(typeof body.extra?.login_count).toBe("number");
    expect(typeof body.extra?.newsletter).toBe("boolean");
    expect(body).not.toHaveProperty("hire_date");
    expect(body).not.toHaveProperty("newsletter");
    expect(body).not.toHaveProperty("login_count");
    expect(body).not.toHaveProperty("backup_email");
    expect(body).not.toHaveProperty("custom_field");
});

it("rejects an invalid username without calling the API", async () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "bad user!" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(await screen.findByText(/Usernames must be 1 to 100 characters/)).toBeInTheDocument();
    expect(postNewUser).not.toHaveBeenCalled();
});

it("notifies an error and keeps the dialog open when creation fails", async () => {
    vi.mocked(postNewUser).mockRejectedValue(new Error("boom"));

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(mockCreateError).toHaveBeenCalledWith("Error creating user"));
    expect(onClose).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(byId("new-user-username").value).toBe("jane");
    expect(submit()).toBeEnabled();
    expect(byId("new-user-cancel")).toBeEnabled();
});

it("closes when cancel is clicked", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(byId("new-user-cancel"));

    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(postNewUser).not.toHaveBeenCalled();
});

it("does not render the form while the metadata is loading", () => {
    mocks.metadata = undefined;
    mocks.metadataLoading = true;

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(byId("new-user-username")).toBeNull();
    expect(byId("new-user-submit")).toBeNull();
});

it("shows an error without the raw message when the metadata fails to load", () => {
    mocks.metadata = undefined;
    mocks.metadataError = new Error("boom");

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("Error loading the user attributes")).toBeInTheDocument();
    expect(screen.queryByText(/boom/)).toBeNull();
    expect(byId("new-user-submit")).toBeNull();
});

it("shows an error without the raw message when the groups fail to load", () => {
    mocks.groupsError = new Error("boom");

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("Error loading groups")).toBeInTheDocument();
    expect(screen.queryByText(/boom/)).toBeNull();
    expect(byId("new-user-submit")).toBeNull();
});

it("shows the translated message when the metadata load is refused", () => {
    mocks.metadata = undefined;
    mocks.metadataError = new ServiceError("Failed", 429, "rate_limited");

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("You have made too many requests")).toBeInTheDocument();
});

it("treats 207 as created with a warning", async () => {
    vi.mocked(postNewUser).mockResolvedValue({ warning: "user_create_incomplete" });

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(onSuccess).toHaveBeenCalledOnce();
    expect(mockCreateWarn).toHaveBeenCalledWith("The user has been created but metadata creation failed");
    expect(mockCreateSuccess).not.toHaveBeenCalled();
    expect(mockCreateError).not.toHaveBeenCalled();
});

const failureCodeCases = [
    {
        code: "user_username_invalid",
        expected:
            "The username must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address",
        name: "shows the translated message for user_username_invalid",
        status: 400,
    },
    {
        code: "user_display_name_invalid",
        expected: "The display name must be 1 to 100 printable characters with no line breaks or control characters",
        name: "shows the translated message for user_display_name_invalid",
        status: 400,
    },
    {
        code: "user_email_multiple",
        expected: "Only one email address is supported",
        name: "shows the translated message for user_email_multiple",
        status: 400,
    },
    {
        code: "user_invalid",
        expected: "The user details are invalid",
        name: "shows the translated message for user_invalid",
        status: 400,
    },
    {
        code: "user_already_exists",
        expected: "User already exists",
        name: "shows the translated message for user_already_exists",
        status: 409,
    },
];

describe("creation failures", () => {
    for (const tc of failureCodeCases) {
        it(tc.name, async () => {
            vi.mocked(postNewUser).mockRejectedValue(
                new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                    data: { code: tc.code, message: "raw", status: "KO" },
                    status: tc.status,
                } as AxiosResponse),
            );

            render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

            fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
            fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

            await act(async () => {
                fireEvent.click(submit());
            });

            await waitFor(() => expect(mockCreateError).toHaveBeenCalledWith(tc.expected));
            expect(onClose).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();
        });
    }
});

it("closes immediately on cancel after the untouched additional fields were shown and hidden", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.click(screen.getByText("Hide Additional Fields"));
    fireEvent.click(byId("new-user-cancel"));

    expect(screen.queryByText("Unsaved Changes")).not.toBeInTheDocument();
    expect(onClose).toHaveBeenCalledOnce();
});

it("asks for confirmation on cancel when an edited additional field was hidden", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("new-user-display_name"), { target: { value: "Jane" } });
    fireEvent.click(screen.getByText("Hide Additional Fields"));
    fireEvent.click(byId("new-user-cancel"));

    expect(screen.getByText("Unsaved Changes")).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
});

it("shows the form and no groups error when the groups are not needed", () => {
    mocks.groupsError = new Error("cached failure");
    mocks.metadata = {
        ...ldapMetadata,
        supported_attributes: { ...ldapMetadata.supported_attributes, groups: { multiple: true, type: "text" } },
    };

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.queryByText("Error loading groups")).not.toBeInTheDocument();
    expect(byId("new-user-username")).toBeInTheDocument();
});

it("asks for confirmation on cancel when there are unsaved changes", () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.click(byId("new-user-cancel"));

    expect(screen.getByText("Unsaved Changes")).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();

    fireEvent.click(byId("verify-exit-cancel"));

    expect(onClose).not.toHaveBeenCalled();

    expect(onSuccess).not.toHaveBeenCalled();
    expect(byId("new-user-username").value).toBe("jane");

    fireEvent.click(byId("new-user-cancel"));
    fireEvent.click(byId("verify-exit-confirm"));

    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(postNewUser).not.toHaveBeenCalled();
});

const elevationCases = [
    {
        elevated: true,
        name: "keeps entered values when the elevation expires and is re-obtained during submit",
        response: { admin_elevation: true },
    },
    {
        elevated: false,
        name: "keeps entered values when the elevation expires and is cancelled during submit",
        response: { admin_elevation: true },
    },
    {
        elevated: true,
        name: "keeps entered values when reauthentication is required during submit",
        response: { reauthentication: true },
    },
];

describe("admin elevation during submit", () => {
    for (const tc of elevationCases) {
        it(tc.name, async () => {
            const actual = await vi.importActual<typeof import("@services/UserManagement")>("@services/UserManagement");
            vi.mocked(postNewUser).mockImplementation(actual.postNewUser);
            vi.mocked(PostWithWarning)
                .mockReset()
                .mockRejectedValueOnce(
                    new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                        data: { data: tc.response, status: "KO" },
                        status: 403,
                    } as AxiosResponse),
                )
                .mockResolvedValueOnce({});

            let finish: (_ok: boolean) => void = () => undefined;
            const handler = vi.fn(() => new Promise<boolean>((resolve) => (finish = resolve)));
            setAdminElevationHandler(handler);

            render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

            fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
            fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

            await act(async () => {
                fireEvent.click(submit());
            });

            await waitFor(() => expect(handler).toHaveBeenCalledOnce());
            expect(byId("new-user-username").value).toBe("jane");
            expect(byId("new-user-password").value).toBe("secret");
            expect(onClose).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();

            await act(async () => {
                finish(tc.elevated);
            });

            const calls = vi.mocked(PostWithWarning).mock.calls;

            if (tc.elevated) {
                await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
                expect(onSuccess).toHaveBeenCalledOnce();
                expect(calls).toHaveLength(2);
                expect(calls[1]).toEqual(calls[0]);
                expect(calls[1][1]).toMatchObject({ password: "secret", username: "jane" });
                expect(mockCreateSuccess).toHaveBeenCalledWith("User created successfully.");
            } else {
                await waitFor(() =>
                    expect(mockCreateInfo).toHaveBeenCalledWith(
                        "The administrator session was not verified so no changes were made",
                    ),
                );
                expect(mockCreateError).not.toHaveBeenCalled();
                expect(calls).toHaveLength(1);
                expect(onClose).not.toHaveBeenCalled();
                expect(onSuccess).not.toHaveBeenCalled();
                expect(byId("new-user-username").value).toBe("jane");
                expect(byId("new-user-password").value).toBe("secret");
            }
        });
    }
});

it("does not accept a second submit while the elevation prompt is open", async () => {
    const actual = await vi.importActual<typeof import("@services/UserManagement")>("@services/UserManagement");
    vi.mocked(postNewUser).mockImplementation(actual.postNewUser);
    vi.mocked(PostWithWarning)
        .mockReset()
        .mockRejectedValueOnce(
            new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                data: { data: { admin_elevation: true }, status: "KO" },
                status: 403,
            } as AxiosResponse),
        )
        .mockResolvedValueOnce({});

    let finish: (_ok: boolean) => void = () => undefined;
    const handler = vi.fn(() => new Promise<boolean>((resolve) => (finish = resolve)));
    setAdminElevationHandler(handler);

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(handler).toHaveBeenCalledOnce());
    expect(submit()).toBeDisabled();

    await act(async () => {
        fireEvent.submit(form());
        fireEvent.click(submit());
    });

    expect(handler).toHaveBeenCalledOnce();
    expect(PostWithWarning).toHaveBeenCalledOnce();

    await act(async () => {
        finish(true);
    });

    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(PostWithWarning).toHaveBeenCalledTimes(2);
    expect(onSuccess).toHaveBeenCalledOnce();
    expect(postNewUser).toHaveBeenCalledOnce();
});

it("shows a required standard optional field among the default fields", () => {
    mocks.metadata = { ...ldapMetadata, required_attributes: ["username", "password", "phone_number"] };

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(byId("new-user-phone_number")).toBeInTheDocument();
    expect(byId("new-user-display_name")).toBeNull();
});

it("shows a spinner and no form while the groups are loading", () => {
    mocks.groups = undefined;
    mocks.groupsLoading = true;

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(document.querySelector('[data-slot="spinner"]')).toBeInTheDocument();
    expect(byId("new-user-submit")).toBeNull();
});

it("hides the additional fields toggle when every field is shown by default", () => {
    mocks.metadata = {
        ...ldapMetadata,
        required_attributes: ["username", "password"],
        supported_attributes: {
            password: { type: "password" },
            username: { type: "text" },
        },
    };

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.queryByText("Show Additional Fields")).not.toBeInTheDocument();
});

it("orders several required standard fields by their standard position", () => {
    mocks.metadata = {
        ...ldapMetadata,
        required_attributes: ["username", "password", "phone_number", "display_name"],
    };

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    const displayName = byId("new-user-display_name");
    const phoneNumber = byId("new-user-phone_number");

    expect(displayName.compareDocumentPosition(phoneNumber) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("blocks creating a user whose password is longer than the maximum bytes", async () => {
    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "é".repeat(129) } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(await screen.findByText("The password must not be longer than {{max}} bytes")).toBeInTheDocument();
    expect(postNewUser).not.toHaveBeenCalled();
});

it("creates a user whose password is exactly the maximum bytes", async () => {
    vi.mocked(postNewUser).mockResolvedValue({});

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "é".repeat(128) } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(postNewUser).toHaveBeenCalledOnce());
});

describe("required extra attributes", () => {
    const testCases = [
        { name: "shows a required extra named with the prefix", required: "extra.custom_field" },
        { name: "shows a required extra named without the prefix", required: "custom_field" },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            mocks.metadata = { ...ldapMetadata, required_attributes: ["username", "password", tc.required] };

            render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

            const field = byId("new-user-extra-custom_field");

            expect(field).toBeInTheDocument();
            expect(field).toBeRequired();
            expect(byId("new-user-display_name")).toBeNull();
            expect(
                byId("new-user-password").compareDocumentPosition(field) & Node.DOCUMENT_POSITION_FOLLOWING,
            ).toBeTruthy();

            fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
            fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });

            await act(async () => {
                fireEvent.submit(form());
            });

            expect(postNewUser).not.toHaveBeenCalled();
        });
    }
});

it("submits an extra attribute whose name contains a period under its literal name", async () => {
    vi.mocked(postNewUser).mockResolvedValue({});
    mocks.metadata = {
        ...ldapMetadata,
        supported_attributes: { ...ldapMetadata.supported_attributes, "extra.cost.center": { type: "text" } },
    };

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.change(byId("new-user-username"), { target: { value: "jane" } });
    fireEvent.change(byId("new-user-password"), { target: { value: "secret" } });
    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("new-user-extra-cost%2Ecenter"), { target: { value: "42" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(postNewUser).toHaveBeenCalledOnce());

    const extra = vi.mocked(postNewUser).mock.calls[0][0].extra;

    expect(extra).toHaveProperty(["cost.center"], "42");
    expect(extra).not.toHaveProperty("cost");
});

it("keeps the form while the groups are fetched again", () => {
    mocks.groupsLoading = true;

    render(<NewUserDialog open={true} onClose={onClose} onSuccess={onSuccess} />);

    expect(document.querySelector('[data-slot="spinner"]')).toBeInTheDocument();
    expect(byId("new-user-submit")).toBeInTheDocument();
});
