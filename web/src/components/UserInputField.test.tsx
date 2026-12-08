// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect } from "react";

import { revalidateLogic, useForm } from "@tanstack/react-form";
import { act, fireEvent, render, screen } from "@testing-library/react";

import UserFormField from "@components/UserInputField";
import { AttributeMetadata, NameRuleBody } from "@services/UserManagement";

vi.mock("react-i18next", () => ({
    useTranslation: () => ({ t: (key: string, opts?: any) => (opts?.item ? `${key}:${opts.item}` : key) }),
}));

interface HarnessProps {
    name: string;
    meta: AttributeMetadata;
    label?: string;
    description?: string;
    required?: boolean;
    disabled?: boolean;
    options?: string[];
    onGeneratePassword?: () => void;
    generated?: string;
    onSubmit?: (data: any, form: unknown) => void;
    defaultValues?: Record<string, any>;
    usernameRule?: NameRuleBody;
    groupRule?: NameRuleBody;
    idPrefix?: null | string;
    serverError?: string;
}

const usernameRule: NameRuleBody = {
    email_pattern: "^[a-zA-Z0-9+._~!#$%&'*/=?^{|}-]+@[a-zA-Z0-9-.]+\\.[a-zA-Z0-9-]+$",
    max_length: 100,
    min_length: 1,
    pattern: "^[a-zA-Z0-9._-]{1,100}$",
};

const groupRule: NameRuleBody = {
    max_length: 100,
    min_length: 1,
    pattern: "^[a-zA-Z0-9._-]([a-zA-Z0-9._ -]{0,98}[a-zA-Z0-9._-])?$",
};

const Harness = (props: HarnessProps) => {
    const form = useForm({
        defaultValues: (props.defaultValues ?? {}) as any,
        onSubmit: ({ formApi, value }) => props.onSubmit?.(value, formApi),
        validationLogic: revalidateLogic({ mode: "submit", modeAfterSubmission: "change" }),
    });

    const { name, serverError } = props;

    useEffect(() => {
        if (serverError) {
            form.setFieldMeta(name, (meta) => ({ ...meta, errorMap: { ...meta.errorMap, onServer: serverError } }));
        }
    }, [form, name, serverError]);

    return (
        <form
            onSubmit={(event) => {
                event.preventDefault();
                void form.handleSubmit();
            }}
        >
            <UserFormField
                idPrefix={props.idPrefix === null ? undefined : (props.idPrefix ?? "t")}
                field={{
                    description: props.description ?? "",
                    disabled: props.disabled,
                    label: props.label ?? props.name,
                    meta: props.meta,
                    name: props.name,
                    required: props.required ?? false,
                }}
                form={form}
                options={props.options}
                usernameRule={props.usernameRule}
                groupRule={props.groupRule}
                onGeneratePassword={
                    props.generated === undefined
                        ? props.onGeneratePassword
                        : () => form.setFieldValue(name, props.generated)
                }
            />
            <button type="submit">submit</button>
        </form>
    );
};

const byId = (id: string) => document.getElementById(id) as HTMLInputElement;

// Dispatches submit directly so the browser's native constraint validation (required, type=email/url)
// does not swallow the event; this exercises the field validators themselves.
const submitForm = async () => {
    await act(async () => {
        fireEvent.submit(document.querySelector("form")!);
    });
};

// Clicks the submit button so native constraint validation applies, as it would for a real user.
const clickSubmit = async () => {
    await act(async () => {
        fireEvent.click(screen.getByText("submit"));
    });
};

it("renders a text input for a plain text attribute", () => {
    render(<Harness name="nickname" meta={{ type: "text" }} label="Nickname" description="Shown publicly" />);

    expect(byId("t-nickname")).toHaveAttribute("type", "text");
    expect(screen.getByText("Shown publicly")).toBeInTheDocument();
});

it("renders the username field with username validation regardless of type", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="username" meta={{ type: "text" }} usernameRule={usernameRule} onSubmit={onSubmit} />);

    fireEvent.change(byId("t-username"), { target: { value: "bad user!" } });
    await submitForm();

    expect(
        screen.getByText(
            "Usernames must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address.",
        ),
    ).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(byId("t-username"), { target: { value: "good_user-1" } });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ username: "good_user-1" }, expect.anything());
});

describe("username rule from the served metadata", () => {
    const testCases = [
        { name: "accepts a username matching the pattern", rule: usernameRule, submitted: true, value: "john.doe" },
        { name: "accepts an email address", rule: usernameRule, submitted: true, value: "john@example.com" },
        { name: "rejects a comma", rule: usernameRule, submitted: false, value: "john,doe" },
        { name: "rejects an at sign that is not an email", rule: usernameRule, submitted: false, value: "john@" },
        {
            name: "rejects an email over the maximum length",
            rule: usernameRule,
            submitted: false,
            value: `${"a".repeat(95)}@example.com`,
        },
        {
            name: "applies the pattern that was served",
            rule: { ...usernameRule, pattern: "^[a-z]+$" },
            submitted: false,
            value: "john1",
        },
        { name: "applies no client rule when none is served", rule: undefined, submitted: true, value: "john doe," },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            const onSubmit = vi.fn();
            render(<Harness name="username" meta={{ type: "text" }} usernameRule={tc.rule} onSubmit={onSubmit} />);

            fireEvent.change(byId("t-username"), { target: { value: tc.value } });
            await submitForm();

            expect(onSubmit).toHaveBeenCalledTimes(tc.submitted ? 1 : 0);
        });
    }
});

describe("group rule on the free-entry groups field", () => {
    const testCases = [
        { name: "accepts a group name with an inner space", rule: groupRule, submitted: true, value: "dev team" },
        { name: "rejects a symbol", rule: groupRule, submitted: false, value: "dev!" },
        { name: "rejects a semicolon", rule: groupRule, submitted: false, value: "dev;ops" },
        { name: "applies no client rule when none is served", rule: undefined, submitted: true, value: "dev;ops!" },
    ];

    for (const tc of testCases) {
        it(tc.name, async () => {
            const onSubmit = vi.fn();
            render(
                <Harness
                    name="groups"
                    meta={{ multiple: true, type: "text" }}
                    groupRule={tc.rule}
                    onSubmit={onSubmit}
                />,
            );

            const input = byId("t-groups");
            fireEvent.change(input, { target: { value: tc.value } });
            fireEvent.keyDown(input, { key: "Enter" });
            await submitForm();

            expect(onSubmit).toHaveBeenCalledTimes(tc.submitted ? 1 : 0);

            if (!tc.submitted) {
                expect(
                    screen.getByText(
                        "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
                    ),
                ).toBeInTheDocument();
            }
        });
    }

    it("does not apply the group rule to other multi-valued text fields", async () => {
        const onSubmit = vi.fn();
        render(
            <Harness
                name="aliases"
                meta={{ multiple: true, type: "text" }}
                groupRule={groupRule}
                onSubmit={onSubmit}
            />,
        );

        const input = byId("t-aliases");
        fireEvent.change(input, { target: { value: "not a group!" } });
        fireEvent.keyDown(input, { key: "Enter" });
        await submitForm();

        expect(onSubmit).toHaveBeenCalledOnce();
    });
});

it("renders a password input and only shows the generate button when a callback is supplied", () => {
    const { unmount } = render(<Harness name="password" meta={{ type: "password" }} />);

    expect(byId("t-password")).toHaveAttribute("type", "password");
    expect(screen.queryByText("Generate Password")).not.toBeInTheDocument();

    unmount();

    const onGeneratePassword = vi.fn();
    render(<Harness name="password" meta={{ type: "password" }} onGeneratePassword={onGeneratePassword} />);

    fireEvent.click(screen.getByText("Generate Password"));

    expect(onGeneratePassword).toHaveBeenCalledOnce();
    expect(byId("t-generate-password")).toBeInTheDocument();
});

afterEach(() => {
    vi.unstubAllGlobals();
});

it("sets autocomplete to new-password on the password input", () => {
    render(<Harness name="password" meta={{ type: "password" }} />);

    expect(byId("t-password")).toHaveAttribute("autocomplete", "new-password");
});

it("reveals and copies a generated password", async () => {
    const writeText = vi.fn(() => Promise.resolve());

    vi.stubGlobal("navigator", { clipboard: { writeText } });

    render(<Harness name="password" meta={{ type: "password" }} generated="Gen3rated!Pass" />);

    expect(byId("t-password")).toHaveAttribute("type", "password");

    fireEvent.click(screen.getByText("Generate Password"));

    expect(byId("t-password")).toHaveAttribute("type", "text");
    expect(byId("t-password").value).toBe("Gen3rated!Pass");

    await act(async () => {
        fireEvent.click(screen.getByText("Copy"));
    });

    expect(writeText).toHaveBeenCalledWith("Gen3rated!Pass");
});

it("hides the password again when it is typed after being generated", () => {
    render(<Harness name="password" meta={{ type: "password" }} generated="Gen3rated!Pass" />);

    fireEvent.click(screen.getByText("Generate Password"));

    expect(byId("t-password")).toHaveAttribute("type", "text");

    fireEvent.change(byId("t-password"), { target: { value: "Gen3rated!Pass2" } });

    expect(byId("t-password")).toHaveAttribute("type", "password");
    expect(byId("t-password").value).toBe("Gen3rated!Pass2");

    fireEvent.click(screen.getByRole("button", { name: "Show Password" }));

    expect(byId("t-password")).toHaveAttribute("type", "text");
});

it("renders the groups field as a multi-select over the supplied options", () => {
    render(<Harness name="groups" meta={{ multiple: true, type: "groups" }} options={["admins", "dev"]} />);

    const combobox = screen.getByRole("combobox");
    expect(combobox).toBeInTheDocument();

    fireEvent.mouseDown(combobox);

    expect(screen.getByText("admins")).toBeInTheDocument();
    expect(screen.getByText("dev")).toBeInTheDocument();
});

it("validates a single email attribute", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="mail" meta={{ type: "email" }} onSubmit={onSubmit} />);

    expect(byId("t-mail")).toHaveAttribute("type", "email");

    fireEvent.change(byId("t-mail"), { target: { value: "nope" } });
    await submitForm();

    expect(screen.getByText("Invalid email address")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
});

it("validates a comma separated multi email attribute", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="mail" meta={{ multiple: true, type: "email" }} label="Email" onSubmit={onSubmit} />);

    expect(screen.getByLabelText("{{item}} (comma-separated):Email")).toBeInTheDocument();

    const input = byId("t-mail");

    fireEvent.change(input, { target: { value: "a@b.co" } });
    fireEvent.keyDown(input, { key: "," });
    fireEvent.change(input, { target: { value: "nope" } });
    fireEvent.keyDown(input, { key: "Enter" });
    await submitForm();

    expect(screen.getByText("One or more invalid email addresses")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.click(screen.getByLabelText("Remove {{item}}:nope"));
    fireEvent.change(input, { target: { value: "c@d.co" } });
    fireEvent.keyDown(input, { key: "Enter" });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ mail: ["a@b.co", "c@d.co"] }, expect.anything());
});

it("renders a date input for the birthdate attribute", () => {
    render(<Harness name="birthdate" meta={{ type: "text" }} />);

    expect(byId("t-birthdate")).toHaveAttribute("type", "date");
});

describe("telephone attributes", () => {
    const testCases = [
        { name: "accepts a number with brackets and hyphen", valid: true, value: "+1 (555) 123-4567" },
        { name: "accepts an Australian number", valid: true, value: "+61 2 9999 9999" },
        { name: "accepts a UK number", valid: true, value: "020 7946 0958" },
        { name: "accepts dots", valid: true, value: "555.123.4567" },
        { name: "accepts the minimum length", valid: true, value: "123" },
        { name: "accepts the maximum length", valid: true, value: "1".repeat(32) },
        { name: "rejects letters", valid: false, value: "abc" },
        { name: "rejects fewer than 3 characters", valid: false, value: "12" },
        { name: "rejects more than 32 characters", valid: false, value: "1".repeat(33) },
        { name: "rejects a plus that is not leading", valid: false, value: "555+1234" },
        { name: "rejects a trailing plus", valid: false, value: "5551234+" },
    ];

    it("renders a tel input", () => {
        render(<Harness name="phone_number" meta={{ type: "tel" }} />);

        expect(byId("t-phone_number")).toHaveAttribute("type", "tel");
    });

    for (const tc of testCases) {
        it(tc.name, async () => {
            const onSubmit = vi.fn();
            render(<Harness name="phone_number" meta={{ type: "tel" }} onSubmit={onSubmit} />);

            fireEvent.change(byId("t-phone_number"), { target: { value: tc.value } });
            await submitForm();

            expect(onSubmit).toHaveBeenCalledTimes(tc.valid ? 1 : 0);

            if (!tc.valid) {
                expect(screen.getByText("Invalid phone number")).toBeInTheDocument();
            }
        });
    }
});

describe("display name", () => {
    it("limits the input to 100 characters", () => {
        render(<Harness name="display_name" meta={{ type: "text" }} />);

        expect(byId("t-display_name")).toHaveAttribute("maxlength", "100");
    });

    it("does not limit other text inputs", () => {
        render(<Harness name="nickname" meta={{ type: "text" }} />);

        expect(byId("t-nickname")).not.toHaveAttribute("maxlength");
    });
});

it("validates url attributes", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="website" meta={{ type: "url" }} onSubmit={onSubmit} />);

    fireEvent.change(byId("t-website"), { target: { value: "not a url" } });
    await submitForm();

    expect(screen.getByText("Invalid {{item}}:URL")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(byId("t-website"), { target: { value: "https://example.com" } });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledOnce();
});

it("renders a number input that submits a number", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="age" meta={{ type: "number" }} onSubmit={onSubmit} />);

    fireEvent.change(byId("t-age"), { target: { value: "42" } });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ age: 42 }, expect.anything());
});

it("renders a checkbox that submits a boolean", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="active" meta={{ type: "checkbox" }} label="Active" onSubmit={onSubmit} />);

    expect(screen.getByText("Active")).toBeInTheDocument();

    fireEvent.click(byId("t-active"));
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ active: true }, expect.anything());
});

it("renders a free text multi-value input for multiple text attributes", () => {
    render(<Harness name="aliases" meta={{ multiple: true, type: "text" }} label="Aliases" />);

    expect(screen.getByRole("combobox")).toBeInTheDocument();
    expect(screen.getByLabelText("{{item}} (Press Enter to add multiple):Aliases")).toBeInTheDocument();
});

it("reports required fields on submit", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="given_name" meta={{ type: "text" }} label="Given Name" required onSubmit={onSubmit} />);

    await submitForm();

    expect(screen.getByText("{{item}} is required:Given Name")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
});

it("reports required translated fields on submit", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="mail" meta={{ type: "email" }} label="Email" required onSubmit={onSubmit} />);

    await submitForm();

    expect(screen.getByText("{{item}} is required:Email")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
});

it("lets native constraint validation block submission of an empty required field", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="given_name" meta={{ type: "text" }} label="Given Name" required onSubmit={onSubmit} />);

    expect(byId("t-given_name")).toBeRequired();

    await clickSubmit();

    expect(onSubmit).not.toHaveBeenCalled();
});

it("accepts an array default value for a multi email attribute", async () => {
    const onSubmit = vi.fn();
    render(
        <Harness
            name="mail"
            meta={{ multiple: true, type: "email" }}
            defaultValues={{ mail: ["a@b.co", "c@d.co"] }}
            onSubmit={onSubmit}
        />,
    );

    await submitForm();

    expect(onSubmit).toHaveBeenCalledOnce();
});

it("shows the error for a nested address field", async () => {
    render(<Harness name="address.locality" meta={{ type: "text" }} label="Locality" required />);

    await submitForm();

    expect(screen.getByText("{{item}} is required:Locality")).toBeInTheDocument();
});

it("shows the error for an extra attribute", async () => {
    render(<Harness name="extra.nickname" meta={{ type: "text" }} label="Nick" required />);

    await submitForm();

    expect(screen.getByText("{{item}} is required:Nick")).toBeInTheDocument();
});

it("submits false for an untouched required checkbox", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="extra.flag" meta={{ type: "checkbox" }} label="Flag" required onSubmit={onSubmit} />);

    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ extra: { flag: false } }, expect.anything());
});

it("omits an empty optional number", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="extra.age" meta={{ type: "number" }} onSubmit={onSubmit} />);

    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({}, expect.anything());

    fireEvent.change(byId("t-extra-age"), { target: { value: "42" } });
    await submitForm();

    expect(onSubmit).toHaveBeenLastCalledWith({ extra: { age: 42 } }, expect.anything());
});

it("renders multiple number inputs", async () => {
    render(
        <Harness
            name="extra.nums"
            meta={{ multiple: true, type: "number" }}
            defaultValues={{ extra: { nums: [1, 2] } }}
        />,
    );

    expect(screen.getByText("1")).toBeInTheDocument();
    expect(screen.getByText("2")).toBeInTheDocument();
});

it("submits an array for a multi-valued number extra", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="extra.nums" meta={{ multiple: true, type: "number" }} onSubmit={onSubmit} />);

    const input = byId("t-extra-nums");
    fireEvent.change(input, { target: { value: "7" } });
    fireEvent.keyDown(input, { key: "Enter" });
    fireEvent.change(input, { target: { value: "8" } });
    fireEvent.keyDown(input, { key: "Enter" });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ extra: { nums: [7, 8] } }, expect.anything());
});

it("rejects a non numeric entry in a multi-valued number extra", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="extra.nums" meta={{ multiple: true, type: "number" }} label="Nums" onSubmit={onSubmit} />);

    const input = byId("t-extra-nums");
    fireEvent.change(input, { target: { value: "abc" } });
    fireEvent.keyDown(input, { key: "Enter" });
    await submitForm();

    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText("Invalid {{item}}:Nums")).toBeInTheDocument();
});

it("submits an array for a multi-valued boolean extra", async () => {
    const onSubmit = vi.fn();
    render(
        <Harness
            name="extra.flags"
            meta={{ multiple: true, type: "checkbox" }}
            defaultValues={{ extra: { flags: [true] } }}
            onSubmit={onSubmit}
        />,
    );

    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ extra: { flags: [true] } }, expect.anything());
});

it("submits an array for a multi-valued boolean extra when none is chosen", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="extra.flags" meta={{ multiple: true, type: "checkbox" }} onSubmit={onSubmit} />);

    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ extra: { flags: [] } }, expect.anything());
});

describe("multi-valued extras of other types", () => {
    const testCases = [
        { name: "tel", type: "tel" },
        { name: "url", type: "url" },
        { name: "date", type: "date" },
    ] as const;

    for (const tc of testCases) {
        it(`submits an array for a multi-valued ${tc.name} extra`, async () => {
            const onSubmit = vi.fn();
            render(<Harness name="extra.v" meta={{ multiple: true, type: tc.type }} onSubmit={onSubmit} />);

            const input = byId("t-extra-v");
            fireEvent.change(input, { target: { value: "x" } });
            fireEvent.keyDown(input, { key: "Enter" });
            await submitForm();

            expect(onSubmit).toHaveBeenCalledWith({ extra: { v: ["x"] } }, expect.anything());
        });
    }
});

describe("disables the input", () => {
    const testCases = [
        { meta: { type: "text" }, name: "text" },
        { meta: { type: "number" }, name: "number" },
        { meta: { type: "checkbox" }, name: "checkbox" },
        { meta: { multiple: true, type: "text" }, name: "multi text" },
        { meta: { multiple: true, type: "number" }, name: "multi number" },
    ] as const;

    for (const tc of testCases) {
        it(tc.name, () => {
            render(<Harness name="extra.a" meta={tc.meta as AttributeMetadata} disabled />);

            expect(byId("t-extra-a")).toBeDisabled();
        });
    }
});

it("requires a value for a required multi-valued number extra", async () => {
    const onSubmit = vi.fn();
    render(
        <Harness
            name="extra.nums"
            meta={{ multiple: true, type: "number" }}
            label="Nums"
            required
            onSubmit={onSubmit}
        />,
    );

    await submitForm();

    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText("{{item}} is required:Nums")).toBeInTheDocument();
});

it("renders an empty multi-valued number extra when the stored value is a scalar", () => {
    render(
        <Harness name="extra.nums" meta={{ multiple: true, type: "number" }} defaultValues={{ extra: { nums: 5 } }} />,
    );

    expect(screen.queryByText("5")).toBeNull();
});

it("chooses a value for a multi-valued boolean extra", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="extra.flags" meta={{ multiple: true, type: "checkbox" }} onSubmit={onSubmit} />);

    fireEvent.focus(byId("t-extra-flags"));
    fireEvent.keyDown(byId("t-extra-flags"), { key: "ArrowDown" });
    fireEvent.keyDown(byId("t-extra-flags"), { key: "Enter" });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ extra: { flags: [true] } }, expect.anything());
});

describe("disabled fields skip validation", () => {
    const testCases = [
        {
            expected: { username: "bad user!" },
            field: "username",
            meta: { type: "text" },
            name: "submits when a disabled username fails the rule",
            required: false,
            stored: { username: "bad user!" },
        },
        {
            expected: { common_name: "" },
            field: "common_name",
            meta: { type: "text" },
            name: "submits when a required disabled common_name is empty",
            required: true,
            stored: { common_name: "" },
        },
        {
            expected: { extra: { nums: [] } },
            field: "extra.nums",
            meta: { multiple: true, type: "number" },
            name: "submits when a required disabled multi-valued number is empty",
            required: true,
            stored: {},
        },
        {
            expected: { extra: { n: undefined } },
            field: "extra.n",
            meta: { type: "number" },
            name: "submits when a disabled number holds text",
            required: true,
            stored: {},
        },
    ] as const;

    for (const tc of testCases) {
        it(tc.name, async () => {
            const onSubmit = vi.fn();
            render(
                <Harness
                    name={tc.field}
                    meta={tc.meta as AttributeMetadata}
                    required={tc.required}
                    disabled
                    usernameRule={usernameRule}
                    defaultValues={tc.stored}
                    onSubmit={onSubmit}
                />,
            );

            await submitForm();

            expect(onSubmit).toHaveBeenCalledTimes(1);
        });
    }
});

it("labels multi-valued fields through the translation function", () => {
    render(<Harness name="extra.nums" meta={{ multiple: true, type: "number" }} label="Nums" />);

    expect(screen.getByText("{{item}} (Press Enter to add multiple):Nums")).toBeInTheDocument();
});

describe("required single-valued fields", () => {
    const testCases = [
        { name: "tel", type: "tel" },
        { name: "url", type: "url" },
        { name: "date", type: "date" },
        { name: "email", type: "email" },
        { name: "number", type: "number" },
        { name: "text", type: "text" },
    ] as const;

    for (const tc of testCases) {
        it(`blocks an empty required ${tc.name} field`, async () => {
            const onSubmit = vi.fn();
            render(<Harness name="extra.v" meta={{ type: tc.type }} label="V" required onSubmit={onSubmit} />);

            await submitForm();

            expect(onSubmit).not.toHaveBeenCalled();
        });
    }
});

describe("field branches by type", () => {
    it("associates the label with the input when no id prefix is given", () => {
        render(<Harness idPrefix={null} name="secret" meta={{ type: "password" }} onGeneratePassword={() => {}} />);

        expect(screen.getByLabelText("secret")).toHaveAttribute("type", "password");
    });

    it("describes a field with its description", () => {
        render(<Harness name="nickname" meta={{ type: "text" }} description="Shown to others" />);

        expect(screen.getByLabelText("nickname")).toHaveAccessibleDescription("Shown to others");
    });

    it("describes a field with its error in place of its description", async () => {
        render(<Harness name="nickname" meta={{ type: "text" }} description="Shown to others" serverError="Taken" />);

        expect(await screen.findByLabelText("nickname")).toHaveAccessibleDescription("Taken");
    });

    it("leaves a field without a description undescribed", () => {
        render(<Harness name="nickname" meta={{ type: "text" }} />);

        expect(screen.getByLabelText("nickname")).not.toHaveAttribute("aria-describedby");
    });

    it("describes a multi-valued field through its combobox", () => {
        render(<Harness name="alt_mail" meta={{ multiple: true, type: "email" }} description="Other addresses" />);

        expect(screen.getByRole("combobox")).toHaveAccessibleDescription("Other addresses");
    });

    it("renders a multi-valued email through the metadata type", () => {
        render(<Harness name="alt_mail" meta={{ multiple: true, type: "email" }} label="Alt" />);

        expect(screen.getByText("{{item}} (comma-separated):Alt")).toBeInTheDocument();
        expect(screen.getByRole("combobox")).toBeInTheDocument();
    });

    it("validates a scalar stored value of a multi-valued email", async () => {
        const onSubmit = vi.fn();

        render(
            <Harness
                defaultValues={{ alt_mail: "not-an-email" }}
                name="alt_mail"
                meta={{ multiple: true, type: "email" }}
                onSubmit={onSubmit}
            />,
        );

        expect(screen.queryByText("not-an-email")).not.toBeInTheDocument();

        await submitForm();

        expect(screen.getByText("One or more invalid email addresses")).toBeInTheDocument();
        expect(onSubmit).not.toHaveBeenCalled();
    });

    it("renders a password through the metadata type and toggles its visibility", () => {
        render(<Harness name="secret" meta={{ type: "password" }} />);

        expect(byId("t-secret")).toHaveAttribute("type", "password");

        fireEvent.click(screen.getByRole("button", { name: "Show Password" }));

        expect(byId("t-secret")).toHaveAttribute("type", "text");

        fireEvent.click(screen.getByRole("button", { name: "Hide Password" }));

        expect(byId("t-secret")).toHaveAttribute("type", "password");
    });

    it("shows the error of a password field instead of its description", () => {
        render(
            <Harness
                description="Pick a strong one"
                name="secret"
                meta={{ type: "password" }}
                serverError="Too weak"
            />,
        );

        expect(screen.getByText("Too weak")).toBeInTheDocument();
        expect(screen.queryByText("Pick a strong one")).not.toBeInTheDocument();
    });

    it("shows the description of a password field without an error", () => {
        render(<Harness description="Pick a strong one" name="secret" meta={{ type: "password" }} />);

        expect(screen.getByText("Pick a strong one")).toBeInTheDocument();
    });

    it("requires a multi-valued text field", async () => {
        const onSubmit = vi.fn();

        render(
            <Harness label="Tags" name="tags" meta={{ multiple: true, type: "text" }} onSubmit={onSubmit} required />,
        );

        await submitForm();

        expect(screen.getByText("{{item}} is required:Tags")).toBeInTheDocument();
        expect(onSubmit).not.toHaveBeenCalled();
    });

    it("renders the multi-valued text error instead of the description and ignores a scalar stored value", () => {
        render(
            <Harness
                defaultValues={{ tags: "scalar" }}
                description="Some tags"
                name="tags"
                meta={{ multiple: true, type: "text" }}
                serverError="Server says no"
            />,
        );

        expect(screen.getByText("Server says no")).toBeInTheDocument();
        expect(screen.queryByText("Some tags")).not.toBeInTheDocument();
        expect(screen.queryByText("scalar")).not.toBeInTheDocument();
    });

    it("renders the groups field without options and with a scalar stored value", () => {
        render(
            <Harness
                defaultValues={{ groups: "scalar" }}
                description="Pick groups"
                name="groups"
                meta={{ multiple: true, type: "groups" }}
            />,
        );

        expect(screen.getByRole("combobox")).toBeInTheDocument();
        expect(screen.getByText("Pick groups")).toBeInTheDocument();
        expect(screen.queryByText("scalar")).not.toBeInTheDocument();
    });

    it("requires the groups field and shows its error", async () => {
        const onSubmit = vi.fn();

        render(
            <Harness
                label="Groups"
                name="groups"
                meta={{ multiple: true, type: "groups" }}
                onSubmit={onSubmit}
                required
            />,
        );

        await submitForm();

        expect(screen.getByText("{{item}} is required:Groups")).toBeInTheDocument();
        expect(onSubmit).not.toHaveBeenCalled();
    });

    it("requires a multi-valued email and renders a scalar stored value as empty", async () => {
        const onSubmit = vi.fn();

        render(
            <Harness
                label="Mails"
                name="alt_mail"
                meta={{ multiple: true, type: "email" }}
                onSubmit={onSubmit}
                required
            />,
        );

        await submitForm();

        expect(screen.getByText("{{item}} is required:Mails")).toBeInTheDocument();
        expect(onSubmit).not.toHaveBeenCalled();
    });

    it("renders a checkbox description and its error", () => {
        const { unmount } = render(
            <Harness description="Allow it" label="Allowed" name="allowed" meta={{ type: "checkbox" }} />,
        );

        expect(screen.getByText("Allow it")).toBeInTheDocument();

        unmount();

        render(
            <Harness
                description="Allow it"
                label="Allowed"
                name="allowed"
                meta={{ type: "checkbox" }}
                serverError="Nope"
            />,
        );

        expect(screen.getByText("Nope")).toBeInTheDocument();
        expect(screen.queryByText("Allow it")).not.toBeInTheDocument();
    });

    it("renders a checkbox without a description or an error", () => {
        const { container } = render(<Harness label="Allowed" name="allowed" meta={{ type: "checkbox" }} />);

        expect(container.querySelector('[data-slot="field-description"]')).toBeNull();
    });
});

it("submits a free-entry groups field that was loaded as null", async () => {
    const onSubmit = vi.fn();
    render(
        <Harness
            name="groups"
            meta={{ multiple: true, type: "text" }}
            groupRule={groupRule}
            defaultValues={{ groups: null }}
            onSubmit={onSubmit}
        />,
    );

    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ groups: null }, expect.anything());
});

it("reports an error instead of throwing for a scalar stored in a multi-valued number extra", async () => {
    const onSubmit = vi.fn();
    render(
        <Harness
            name="extra.nums"
            meta={{ multiple: true, type: "number" }}
            label="Nums"
            defaultValues={{ extra: { nums: 5 } }}
            onSubmit={onSubmit}
        />,
    );

    await submitForm();

    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText("Invalid {{item}}:Nums")).toBeInTheDocument();
});

describe("integers outside the safe range", () => {
    const testCases = [
        { expected: 9007199254740991, name: "submits the largest safe integer as a number", value: "9007199254740991" },
        { expected: "9007199254740993", name: "submits a larger integer as a string", value: "9007199254740993" },
        { expected: "-9007199254740993", name: "submits a smaller integer as a string", value: "-9007199254740993" },
        { expected: 1.5, name: "submits a fraction as a number", value: "1.5" },
        { expected: 12, name: "submits a whole decimal as a number", value: "12.00" },
        {
            expected: "9007199254740993",
            name: "submits a larger whole decimal as an exact string",
            value: "9007199254740993.0",
        },
    ];

    for (const tc of testCases) {
        it(`${tc.name} from a number input`, async () => {
            const onSubmit = vi.fn();
            render(<Harness name="age" meta={{ type: "number" }} onSubmit={onSubmit} />);

            fireEvent.change(byId("t-age"), { target: { value: tc.value } });
            await submitForm();

            expect(onSubmit).toHaveBeenCalledWith({ age: tc.expected }, expect.anything());
        });

        it(`${tc.name} from a multi-valued number extra`, async () => {
            const onSubmit = vi.fn();
            render(<Harness name="extra.nums" meta={{ multiple: true, type: "number" }} onSubmit={onSubmit} />);

            const input = byId("t-extra-nums");
            fireEvent.change(input, { target: { value: tc.value } });
            fireEvent.keyDown(input, { key: "Enter" });
            await submitForm();

            expect(onSubmit).toHaveBeenCalledWith({ extra: { nums: [tc.expected] } }, expect.anything());
        });
    }
});

describe("integers outside the safe range in exponent form", () => {
    it("rejects the value from a number input rather than rounding it", async () => {
        const onSubmit = vi.fn();
        render(<Harness name="age" meta={{ type: "number" }} onSubmit={onSubmit} />);

        fireEvent.change(byId("t-age"), { target: { value: "9.007199254740993e15" } });
        await submitForm();

        expect(onSubmit).not.toHaveBeenCalled();
        expect(screen.getByText("Invalid {{item}}:age")).toBeInTheDocument();
    });

    it("rejects the value from a multi-valued number extra rather than rounding it", async () => {
        const onSubmit = vi.fn();
        render(<Harness name="extra.nums" meta={{ multiple: true, type: "number" }} onSubmit={onSubmit} />);

        const input = byId("t-extra-nums");
        fireEvent.change(input, { target: { value: "9.007199254740993e15" } });
        fireEvent.keyDown(input, { key: "Enter" });
        await submitForm();

        expect(onSubmit).not.toHaveBeenCalled();
    });
});

it("disables the generate password button with the field", () => {
    render(<Harness name="password" meta={{ type: "password" }} disabled onGeneratePassword={vi.fn()} />);

    expect(byId("t-generate-password")).toBeDisabled();
    expect(byId("t-password")).toBeDisabled();
});

it("validates only on submit, then again on every change", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="mail" meta={{ type: "email" }} label="Email" onSubmit={onSubmit} />);

    fireEvent.change(byId("t-mail"), { target: { value: "nope" } });
    fireEvent.blur(byId("t-mail"));

    expect(screen.queryByText("Invalid email address")).not.toBeInTheDocument();
    expect(byId("t-mail")).not.toHaveAttribute("aria-describedby", "t-mail-error");

    await submitForm();

    expect(screen.getByText("Invalid email address")).toBeInTheDocument();
    expect(byId("t-mail")).toHaveAttribute("aria-describedby", "t-mail-error");

    fireEvent.change(byId("t-mail"), { target: { value: "a@b.co" } });

    expect(screen.queryByText("Invalid email address")).not.toBeInTheDocument();

    fireEvent.change(byId("t-mail"), { target: { value: "still nope" } });

    expect(screen.getByText("Invalid email address")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();
});

it("submits the group chosen from the options", async () => {
    const onSubmit = vi.fn();
    render(
        <Harness
            name="groups"
            meta={{ multiple: true, type: "groups" }}
            options={["admins", "dev"]}
            onSubmit={onSubmit}
        />,
    );

    fireEvent.focus(byId("t-groups"));
    fireEvent.keyDown(byId("t-groups"), { key: "ArrowDown" });
    fireEvent.keyDown(byId("t-groups"), { key: "Enter" });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ groups: ["admins"] }, expect.anything());
});

it("renders an empty input for a stored null text value", () => {
    render(<Harness name="nickname" meta={{ type: "text" }} defaultValues={{ nickname: null }} />);

    expect(byId("t-nickname").value).toBe("");
});

const NumberValueHarness = () => {
    const form = useForm({ defaultValues: { age: 5 } as any });

    return (
        <>
            <UserFormField
                idPrefix="t"
                field={{ description: "", label: "Age", meta: { type: "number" }, name: "age", required: false }}
                form={form}
            />
            <button type="button" onClick={() => form.setFieldValue("age", 7)}>
                set
            </button>
            <button type="button" onClick={() => form.reset()}>
                reset
            </button>
            <button type="button" onClick={() => form.setFieldValue("age", 2 ** 53 + 2)}>
                set unsafe
            </button>
            <button type="button" onClick={() => form.setFieldValue("age", Number.NaN)}>
                set nan
            </button>
        </>
    );
};

it("keeps partial number input and shows values set from outside the input", () => {
    render(<NumberValueHarness />);

    expect(byId("t-age").value).toBe("5");

    fireEvent.change(byId("t-age"), { target: { value: "1.0" } });

    expect(byId("t-age").value).toBe("1.0");

    fireEvent.click(screen.getByText("set"));

    expect(byId("t-age").value).toBe("7");

    fireEvent.click(screen.getByText("reset"));

    expect(byId("t-age").value).toBe("5");
});

it("settles on a value set from outside that does not parse back to itself", () => {
    render(<NumberValueHarness />);

    fireEvent.click(screen.getByText("set unsafe"));

    expect(byId("t-age").value).toBe("9007199254740994");

    fireEvent.click(screen.getByText("set nan"));

    expect(byId("t-age").value).toBe("");
});

it("rejects a password longer than the maximum bytes", async () => {
    const onSubmit = vi.fn();
    render(<Harness name="password" meta={{ type: "password" }} onSubmit={onSubmit} />);

    fireEvent.change(byId("t-password"), { target: { value: "é".repeat(129) } });
    await submitForm();

    expect(screen.getByText("The password must not be longer than {{max}} bytes")).toBeInTheDocument();
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.change(byId("t-password"), { target: { value: "é".repeat(128) } });
    await submitForm();

    expect(onSubmit).toHaveBeenCalledWith({ password: "é".repeat(128) }, expect.anything());
});
