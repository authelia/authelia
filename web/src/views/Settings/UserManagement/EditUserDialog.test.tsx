// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AxiosError, AxiosResponse } from "axios";

import { useAllGroupsGET } from "@hooks/GroupManagement";
import { useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import { UserDetailsExtended } from "@models/UserManagement";
import { setAdminElevationHandler } from "@services/AdminSessionElevation";
import { PatchWithOptionalResponse } from "@services/Client";
import { getAllGroups } from "@services/GroupManagement";
import { getUserAttributeMetadata, patchChangeUser } from "@services/UserManagement";
import { createQueryWrapper } from "@utils/Testing";
import EditUserDialog from "@views/Settings/UserManagement/EditUserDialog";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({
        t: (key: string, opts?: any) =>
            mocks.translations[key] ?? opts?.defaultValue ?? (opts?.item ? `${key}:${opts.item}` : key),
    }),
}));

const mockCreateError = vi.fn();
const mockCreateSuccess = vi.fn();
const mockCreateInfo = vi.fn();

vi.mock("@contexts/NotificationsContext", () => ({
    useNotifications: () => ({
        createErrorNotification: mockCreateError,
        createInfoNotification: mockCreateInfo,
        createSuccessNotification: mockCreateSuccess,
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
    translations: {} as Record<string, string>,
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
    patchChangeUser: vi.fn(),
}));

vi.mock("@services/Client", () => ({
    PatchWithOptionalResponse: vi.fn(),
}));

// The backend already prefixes extra (non-standard) attribute names with "extra." in
// `supported_attributes` (see FileUserManagement.GetSupportedAttributes), so the fixture key
// below mirrors that shape - "custom_field" alone is not how a real backend ever names it.
const metadata = {
    required_attributes: ["username"],
    supported_attributes: {
        display_name: { type: "text" },
        "extra.custom_field": { type: "text" },
        groups: { multiple: true, type: "groups" },
        last_logged_in: { type: "text" },
        locality: { type: "text" },
        mail: { multiple: true, type: "email" },
        password: { type: "password" },
        username: { type: "text" },
    },
};

const user: UserDetailsExtended = {
    address: { locality: "Paris" },
    display_name: "John",
    extra: { custom_field: "a" },
    groups: ["dev"],
    has_duo: false,
    has_totp: false,
    has_webauthn: false,
    mail: ["john@example.com"],
    username: "john",
};

// A separate metadata/user fixture covering every attribute type UserFormField dispatches on.
// Kept isolated from `metadata`/`user` above (used only by its own test) because the "prefixes
// extra fields" test asserts the *entire* extra sub-object verbatim; adding more extra-typed
// attributes to the shared metadata would leak into that object and break the strict equality.
const allTypesMetadata = {
    required_attributes: ["username"],
    supported_attributes: {
        birthdate: { type: "date" },
        display_name: { type: "text" },
        "extra.backup_email": { type: "email" },
        "extra.custom_field": { type: "text" },
        // extra attribute with a name distinct from "birthdate" so it exercises the generic
        // type-based date dispatch rather than the name-based special-casing "birthdate" gets
        "extra.hire_date": { type: "date" },
        "extra.login_count": { type: "number" },
        "extra.newsletter": { type: "checkbox" },
        groups: { multiple: true, type: "groups" },
        locality: { type: "text" },
        mail: { multiple: true, type: "email" },
        password: { type: "password" },
        phone_number: { type: "tel" },
        username: { type: "text" },
        website: { type: "url" },
    },
};

const allTypesUser: UserDetailsExtended = {
    address: { locality: "Paris" },
    birthdate: "1990-01-01",
    display_name: "John",
    extra: {
        backup_email: "old@example.com",
        custom_field: "a",
        hire_date: "2020-01-01",
        login_count: 3,
        newsletter: false,
    },
    groups: ["dev"],
    has_duo: false,
    has_totp: false,
    has_webauthn: false,
    mail: ["john@example.com"],
    phone_number: "+15551234567",
    username: "john",
    website: "https://example.com",
};

const onClose = vi.fn();
const onSuccess = vi.fn();

const byId = (id: string) => document.getElementById(id) as HTMLInputElement;
const submit = () => byId("edit-user-submit") as unknown as HTMLButtonElement;
const cancel = () => byId("edit-user-cancel") as unknown as HTMLButtonElement;
const form = () => submit().closest("form") as HTMLFormElement;
const pressEscape = () => fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(patchChangeUser).mockReset();
    mockCreateError.mockReset();
    mockCreateSuccess.mockReset();
    mockCreateInfo.mockReset();
    onClose.mockReset();
    onSuccess.mockReset();
    mocks.groups = ["admins", "dev"];
    mocks.groupsError = null;
    mocks.groupsLoading = false;
    mocks.metadata = metadata;
    mocks.metadataError = null;
    mocks.metadataLoading = false;
    mocks.translations = {};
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
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);
    expect(useAllGroupsGET).toHaveBeenLastCalledWith(true);
});

it("requests metadata once", async () => {
    mocks.realQueries = true;
    vi.mocked(getUserAttributeMetadata).mockResolvedValue(mocks.metadata);
    vi.mocked(getAllGroups).mockResolvedValue(["admins", "dev"]);

    const wrapper = createQueryWrapper();
    const { rerender } = render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />, {
        wrapper,
    });

    expect(getUserAttributeMetadata).toHaveBeenCalledOnce();
    expect(getAllGroups).not.toHaveBeenCalled();

    await waitFor(() => expect(getAllGroups).toHaveBeenCalledOnce());

    rerender(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(getUserAttributeMetadata).toHaveBeenCalledOnce();
    expect(getAllGroups).toHaveBeenCalledOnce();

    rerender(<EditUserDialog open={false} user={user} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    await waitFor(() => expect(getUserAttributeMetadata).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(getAllGroups).toHaveBeenCalledTimes(2));
});

it("ignores a second submit while pending", async () => {
    let finish: () => void = () => undefined;
    vi.mocked(patchChangeUser).mockImplementation(() => new Promise<void>((resolve) => (finish = resolve)) as any);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(submit()).toBeDisabled();
    expect(cancel()).toBeDisabled();
    expect(byId("edit-user-display_name")).toBeDisabled();
    expect(byId("edit-user-extra-custom_field")).toBeDisabled();

    await act(async () => {
        fireEvent.submit(form());
    });

    pressEscape();
    fireEvent.keyDown(byId("edit-user-dialog"), { key: "Escape" });

    expect(patchChangeUser).toHaveBeenCalledOnce();
    expect(onClose).not.toHaveBeenCalled();
    expect(screen.queryByText("Unsaved Changes")).not.toBeInTheDocument();

    await act(async () => {
        finish();
    });

    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(onSuccess).toHaveBeenCalledOnce();
    expect(patchChangeUser).toHaveBeenCalledOnce();
});

it("shows saved values when reopened", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    const { rerender } = render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());

    rerender(<EditUserDialog open={false} user={user} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-display_name").value).toBe("Johnny");
    expect(submit()).toBeDisabled();

    const saved = { ...user, display_name: "Johnny" };

    rerender(<EditUserDialog open={false} user={saved} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<EditUserDialog open={true} user={saved} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-display_name").value).toBe("Johnny");
    expect(submit()).toBeDisabled();

    fireEvent.change(byId("edit-user-display_name"), { target: { value: "John" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    expect(patchChangeUser).toHaveBeenLastCalledWith("john", { display_name: "John" }, ["display_name"]);
});

it("shows refetched values while nothing was changed", () => {
    const { rerender } = render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));

    rerender(
        <EditUserDialog open={true} user={{ ...user, display_name: "Jack" }} onClose={onClose} onSuccess={onSuccess} />,
    );

    expect(byId("edit-user-display_name").value).toBe("Jack");
    expect(submit()).toBeDisabled();
});

it("keeps entered values when the user is refetched while editing", () => {
    const { rerender } = render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    rerender(
        <EditUserDialog open={true} user={{ ...user, display_name: "Jack" }} onClose={onClose} onSuccess={onSuccess} />,
    );

    expect(byId("edit-user-display_name").value).toBe("Johnny");
    expect(submit()).toBeEnabled();
});

it("restores the loaded values after exiting without saving", () => {
    const { rerender } = render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });
    fireEvent.click(cancel());
    fireEvent.click(byId("verify-exit-confirm"));

    rerender(<EditUserDialog open={false} user={user} onClose={onClose} onSuccess={onSuccess} />);
    rerender(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-display_name").value).toBe("John");
    expect(submit()).toBeDisabled();
});

it("renders the title with the username and a disabled username field", () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("Edit {{item}}: {{name}}:User")).toBeInTheDocument();
    expect(byId("edit-user-username")).toBeDisabled();
    expect(byId("edit-user-username").value).toBe("john");
    expect(byId("edit-user-password")).toBeNull();
    expect(byId("edit-user-last_logged_in")).toBeNull();
});

it("shows common_name read-only when editing", () => {
    mocks.metadata = {
        ...metadata,
        supported_attributes: { ...metadata.supported_attributes, common_name: { type: "text" } },
    };

    render(
        <EditUserDialog
            open={true}
            user={{ ...user, common_name: "John Doe" } as UserDetailsExtended}
            onClose={onClose}
            onSuccess={onSuccess}
        />,
    );

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-common_name")).toBeDisabled();
    expect(byId("edit-user-display_name")).toBeEnabled();
});

it("shows the description of a read-only field", () => {
    mocks.translations["user_management.attributes.username.description"] = "Cannot be changed";

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("Cannot be changed")).toBeInTheDocument();
});

it("pre-fills the editable fields from the user", () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-display_name").value).toBe("John");
    expect(byId("edit-user-address-locality").value).toBe("Paris");
});

it("keeps save disabled until a field is changed", () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(submit()).toBeDisabled();

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    expect(submit()).toBeEnabled();
});

it("patches only the changed top-level fields with a matching update mask", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("john", { display_name: "Johnny" }, ["display_name"]);
    expect(mockCreateSuccess).toHaveBeenCalledWith("User modified successfully.");
    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledOnce();
});

it("leaves an unset optional field that was shown and hidden again out of the update", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);
    mocks.metadata = {
        ...metadata,
        supported_attributes: { ...metadata.supported_attributes, nickname: { type: "text" } },
    };

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.click(screen.getByText("Hide Additional Fields"));

    expect(submit()).toBeDisabled();

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("john", { display_name: "Johnny" }, ["display_name"]);
});

it("saves an edit when the read-only username fails the rule and leaves it out of the update", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    render(
        <EditUserDialog
            open={true}
            user={{ ...user, username: "bad user!" }}
            onClose={onClose}
            onSuccess={onSuccess}
        />,
    );

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("bad user!", { display_name: "Johnny" }, ["display_name"]);
});

it("sends bare address names in the update mask", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-address-locality"), { target: { value: "Lyon" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());

    const [username, body, mask] = vi.mocked(patchChangeUser).mock.calls[0];
    expect(username).toBe("john");
    expect(mask).toEqual(["locality"]);
    expect(body).toEqual({ address: { locality: "Lyon" } });
});

it("sends an address field of a user without an address", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    render(
        <EditUserDialog open={true} user={{ ...user, address: undefined }} onClose={onClose} onSuccess={onSuccess} />,
    );

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-address-locality").value).toBe("");

    fireEvent.change(byId("edit-user-address-locality"), { target: { value: "Lyon" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("john", { address: { locality: "Lyon" } }, ["locality"]);
});

it("prefixes extra fields in the update mask and nests them under extra", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-extra-custom_field"), { target: { value: "b" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("john", { extra: { custom_field: "b" } }, ["extra.custom_field"]);
});

it("keeps an extra attribute whose name contains a period as one key in the update", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);
    mocks.metadata = {
        ...metadata,
        required_attributes: ["username", "custom_field"],
        supported_attributes: { ...metadata.supported_attributes, "extra.cost.center": { type: "text" } },
    };

    render(
        <EditUserDialog
            open={true}
            user={{ ...user, extra: { "cost.center": "10", custom_field: "a" } }}
            onClose={onClose}
            onSuccess={onSuccess}
        />,
    );

    expect(byId("edit-user-extra-custom_field")).toBeRequired();

    fireEvent.click(screen.getByText("Show Additional Fields"));

    expect(byId("edit-user-extra-cost%2Ecenter").value).toBe("10");

    fireEvent.change(byId("edit-user-extra-cost%2Ecenter"), { target: { value: "20" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("john", { extra: { "cost.center": "20", custom_field: "a" } }, [
        "extra.cost.center",
    ]);
});

it("submits the correct JS type for every additional field type when edited", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);
    mocks.metadata = allTypesMetadata;

    render(<EditUserDialog open={true} user={allTypesUser} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));

    fireEvent.change(byId("edit-user-phone_number"), { target: { value: "+442071234567" } });
    fireEvent.change(byId("edit-user-website"), { target: { value: "https://example.org" } });
    fireEvent.change(byId("edit-user-birthdate"), { target: { value: "1991-02-02" } });
    fireEvent.change(byId("edit-user-extra-hire_date"), { target: { value: "2024-05-01" } });
    fireEvent.click(byId("edit-user-extra-newsletter"));
    fireEvent.change(byId("edit-user-extra-login_count"), { target: { value: "9" } });
    fireEvent.change(byId("edit-user-extra-backup_email"), { target: { value: "new@example.com" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());

    const [username, body, mask] = vi.mocked(patchChangeUser).mock.calls[0];

    expect(username).toBe("john");
    expect(mask).toEqual(
        expect.arrayContaining([
            "phone_number",
            "website",
            "birthdate",
            "extra.hire_date",
            "extra.newsletter",
            "extra.login_count",
            "extra.backup_email",
        ]),
    );
    expect(mask).not.toContain("display_name");
    expect(mask).not.toContain("address.locality");
    expect(mask).not.toContain("groups");

    expect(body.phone_number).toBe("+442071234567");
    expect(body.website).toBe("https://example.org");
    expect(body.birthdate).toBe("1991-02-02");
    expect(body.extra).toEqual({
        backup_email: "new@example.com",
        custom_field: "a",
        hire_date: "2024-05-01",
        login_count: 9,
        newsletter: true,
    });
    expect(typeof body.extra!.login_count).toBe("number");
    expect(typeof body.extra!.newsletter).toBe("boolean");
});

it("notifies an error and keeps the dialog open when the patch fails", async () => {
    vi.mocked(patchChangeUser).mockRejectedValue(new Error("boom"));

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(mockCreateError).toHaveBeenCalledWith("Error modifying user"));
    expect(onClose).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(byId("edit-user-display_name").value).toBe("Johnny");
    expect(byId("edit-user-display_name")).toBeEnabled();
    expect(submit()).toBeEnabled();
    expect(cancel()).toBeEnabled();
});

const failureCodeCases = [
    {
        code: "user_self_demote_forbidden",
        expected: "An administrator cannot remove themselves from the administrator group",
        name: "shows the translated message for user_self_demote_forbidden",
        status: 403,
    },
    {
        code: "user_attribute_required",
        expected: "A required attribute cannot be cleared",
        name: "shows the translated message for user_attribute_required",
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
        code: "user_not_found",
        expected: "User not found",
        name: "shows the translated message when the user was removed",
        status: 404,
    },
];

describe("modification failures", () => {
    for (const tc of failureCodeCases) {
        it(tc.name, async () => {
            vi.mocked(patchChangeUser).mockRejectedValue(
                new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                    data: { code: tc.code, message: "raw", status: "KO" },
                    status: tc.status,
                } as AxiosResponse),
            );

            render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

            fireEvent.click(screen.getByText("Show Additional Fields"));
            fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

            await act(async () => {
                fireEvent.click(submit());
            });

            await waitFor(() => expect(mockCreateError).toHaveBeenCalledWith(tc.expected));
            expect(onClose).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();
        });
    }
});

it("shows an error without the raw message when the metadata fails to load", () => {
    mocks.metadata = undefined;
    mocks.metadataError = new Error("boom");

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("Error loading the user attributes")).toBeInTheDocument();
    expect(screen.queryByText(/boom/)).toBeNull();
    expect(submit()).toBeNull();
});

it("shows an error without the raw message when the groups fail to load", () => {
    mocks.groupsError = new Error("boom");

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("Error loading groups")).toBeInTheDocument();
    expect(screen.queryByText(/boom/)).toBeNull();
    expect(submit()).toBeNull();
});

it("shows the translated message when the groups load is refused", () => {
    mocks.groupsError = new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
        data: { code: "rate_limited", message: "raw", status: "KO" },
        status: 429,
    } as AxiosResponse);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(screen.getByText("You have made too many requests")).toBeInTheDocument();
});

it("closes immediately on cancel when nothing changed", () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(cancel());

    expect(screen.queryByText("Unsaved Changes")).not.toBeInTheDocument();
    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
});

it("asks for confirmation on cancel when there are unsaved changes", () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });
    fireEvent.click(cancel());

    expect(screen.getByText("Unsaved Changes")).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();

    fireEvent.click(byId("verify-exit-cancel"));

    expect(onClose).not.toHaveBeenCalled();

    expect(onSuccess).not.toHaveBeenCalled();
    expect(byId("edit-user-display_name").value).toBe("Johnny");

    fireEvent.click(cancel());
    fireEvent.click(byId("verify-exit-confirm"));

    expect(onClose).toHaveBeenCalledOnce();
    expect(onSuccess).not.toHaveBeenCalled();
    expect(patchChangeUser).not.toHaveBeenCalled();
});

it("renders nothing when closed", () => {
    render(<EditUserDialog open={false} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(byId("edit-user-username")).toBeNull();
    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(false);
    expect(useAllGroupsGET).toHaveBeenLastCalledWith(false);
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
            vi.mocked(patchChangeUser).mockImplementation(actual.patchChangeUser);
            vi.mocked(PatchWithOptionalResponse)
                .mockReset()
                .mockRejectedValueOnce(
                    new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                        data: { data: tc.response, status: "KO" },
                        status: 403,
                    } as AxiosResponse),
                )
                .mockResolvedValueOnce(undefined);

            let finish: (_ok: boolean) => void = () => undefined;
            const handler = vi.fn(() => new Promise<boolean>((resolve) => (finish = resolve)));
            setAdminElevationHandler(handler);

            render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

            fireEvent.click(screen.getByText("Show Additional Fields"));
            fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

            await act(async () => {
                fireEvent.click(submit());
            });

            await waitFor(() => expect(handler).toHaveBeenCalledOnce());
            expect(byId("edit-user-display_name").value).toBe("Johnny");
            expect(onClose).not.toHaveBeenCalled();
            expect(onSuccess).not.toHaveBeenCalled();

            await act(async () => {
                finish(tc.elevated);
            });

            const calls = vi.mocked(PatchWithOptionalResponse).mock.calls;

            if (tc.elevated) {
                await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
                expect(onSuccess).toHaveBeenCalledOnce();
                expect(calls).toHaveLength(2);
                expect(calls[1]).toEqual(calls[0]);
                expect(calls[1]).toEqual([
                    "/api/admin/users/john?update_mask=display_name",
                    { display_name: "Johnny" },
                ]);
                expect(mockCreateSuccess).toHaveBeenCalledWith("User modified successfully.");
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
                expect(byId("edit-user-display_name").value).toBe("Johnny");
            }
        });
    }
});

it("does not accept a second submit while the elevation prompt is open", async () => {
    const actual = await vi.importActual<typeof import("@services/UserManagement")>("@services/UserManagement");
    vi.mocked(patchChangeUser).mockImplementation(actual.patchChangeUser);
    vi.mocked(PatchWithOptionalResponse)
        .mockReset()
        .mockRejectedValueOnce(
            new AxiosError("Request failed", "ERR_BAD_REQUEST", undefined, undefined, {
                data: { data: { admin_elevation: true }, status: "KO" },
                status: 403,
            } as AxiosResponse),
        )
        .mockResolvedValueOnce(undefined);

    let finish: (_ok: boolean) => void = () => undefined;
    const handler = vi.fn(() => new Promise<boolean>((resolve) => (finish = resolve)));
    setAdminElevationHandler(handler);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });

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
    expect(PatchWithOptionalResponse).toHaveBeenCalledOnce();

    await act(async () => {
        finish(true);
    });

    await waitFor(() => expect(onClose).toHaveBeenCalledOnce());
    expect(PatchWithOptionalResponse).toHaveBeenCalledTimes(2);
    expect(onSuccess).toHaveBeenCalledOnce();
    expect(patchChangeUser).toHaveBeenCalledOnce();
});

it("does not request groups when the groups field type is text", () => {
    mocks.metadata = {
        ...metadata,
        supported_attributes: { ...metadata.supported_attributes, groups: { multiple: true, type: "text" } },
    };

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(useUserManagementAttributeMetadataGET).toHaveBeenLastCalledWith(true);
    expect(useAllGroupsGET).toHaveBeenLastCalledWith(false);
});

it("shows a required standard optional field among the default fields", () => {
    mocks.metadata = { ...metadata, required_attributes: ["username", "display_name"] };

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(byId("edit-user-display_name")).toBeInTheDocument();
    expect(screen.queryByText("Show Additional Fields")).toBeInTheDocument();
});

it("shows a spinner and no form while the groups are loading", () => {
    mocks.groups = undefined;
    mocks.groupsLoading = true;

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(document.querySelector('[data-slot="spinner"]')).toBeInTheDocument();
    expect(submit()).toBeNull();
});

it("reports that nothing changed when the form is submitted without edits", async () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    await act(async () => {
        fireEvent.submit(form());
    });

    expect(patchChangeUser).not.toHaveBeenCalled();
    expect(mockCreateSuccess).toHaveBeenCalledWith("No changes to save");
    expect(onClose).toHaveBeenCalledOnce();
});

it("orders several required standard fields by their standard position", () => {
    mocks.metadata = {
        ...metadata,
        required_attributes: ["username", "locality", "display_name"],
        supported_attributes: { ...metadata.supported_attributes, phone_number: { type: "text" } },
    };

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    const displayName = byId("edit-user-display_name");
    const locality = byId("edit-user-address-locality");

    expect(displayName.compareDocumentPosition(locality) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("closes when Escape is pressed and nothing changed", () => {
    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    pressEscape();

    expect(onClose).toHaveBeenCalledOnce();
});

it("leaves a field changed back to its loaded value out of the update mask", async () => {
    vi.mocked(patchChangeUser).mockResolvedValue(undefined);

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    fireEvent.click(screen.getByText("Show Additional Fields"));
    fireEvent.change(byId("edit-user-display_name"), { target: { value: "Johnny" } });
    fireEvent.change(byId("edit-user-extra-custom_field"), { target: { value: "b" } });
    fireEvent.change(byId("edit-user-display_name"), { target: { value: user.display_name } });

    await act(async () => {
        fireEvent.click(submit());
    });

    await waitFor(() => expect(patchChangeUser).toHaveBeenCalledOnce());
    expect(patchChangeUser).toHaveBeenCalledWith("john", { extra: { custom_field: "b" } }, ["extra.custom_field"]);
});

it("keeps the form while the groups are fetched again", () => {
    mocks.groupsLoading = true;

    render(<EditUserDialog open={true} user={user} onClose={onClose} onSuccess={onSuccess} />);

    expect(document.querySelector('[data-slot="spinner"]')).toBeInTheDocument();
    expect(submit()).toBeInTheDocument();
});
