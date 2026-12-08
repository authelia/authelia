// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { ReactNode, useId, useMemo, useState } from "react";

import { AnyFieldApi, ReactFormExtendedApi } from "@tanstack/react-form";
import { EyeIcon, EyeOffIcon } from "lucide-react";
import { useTranslation } from "react-i18next";

import CopyButton from "@components/CopyButton";
import { Button } from "@components/UI/Button";
import { Checkbox } from "@components/UI/Checkbox";
import { Combobox } from "@components/UI/Combobox";
import { Field, FieldDescription, FieldError, FieldLabel } from "@components/UI/Field";
import { Input } from "@components/UI/Input";
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "@components/UI/InputGroup";
import { Label } from "@components/UI/Label";
import { REGEX } from "@constants/Regex";
import { compileNameRule } from "@models/UserManagement";
import { AttributeMetadata, NameRuleBody } from "@services/UserManagement";
import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";

// The fields are driven by server metadata, so their names are only known at runtime.
export type UserForm = ReactFormExtendedApi<any, any, any, any, any, any, any, any, any, any, any, any>;

const INTEGER_PATTERN = /^-?\d+$/;
const INTEGRAL_DECIMAL_PATTERN = /^(-?\d+)\.0*$/;

const toNumberValue = (input: string): number | string => {
    const trimmed = input.trim();
    const integral = INTEGRAL_DECIMAL_PATTERN.exec(trimmed)?.[1] ?? trimmed;
    const parsed = Number(integral);

    if (INTEGER_PATTERN.test(integral)) return Number.isSafeInteger(parsed) ? parsed : integral;

    return Number.isInteger(parsed) && !Number.isSafeInteger(parsed) ? trimmed : parsed;
};

const isNumberValue = (entry: unknown) =>
    typeof entry === "number" ? Number.isFinite(entry) : typeof entry === "string" && INTEGER_PATTERN.test(entry);

interface FieldConfig {
    name: string;
    meta: AttributeMetadata;
    label: string;
    description: string;
    required: boolean;
    disabled?: boolean;
}

interface UserFormFieldProps {
    field: FieldConfig;
    form: UserForm;
    options?: string[];
    onGeneratePassword?: () => void;
    idPrefix?: string;
    usernameRule?: NameRuleBody;
    groupRule?: NameRuleBody;
}

type Validator = (value: unknown) => string | undefined;

const isMissing = (value: unknown) =>
    value === undefined ||
    value === null ||
    value === "" ||
    value === false ||
    (Array.isArray(value) && value.length === 0);

const fieldId = (idPrefix: string, name: string) => `${idPrefix}-${name.replaceAll(".", "-")}`;

const describedBy = (id: string, error: string | undefined, description: string) => {
    if (error) return `${id}-error`;

    return description ? `${id}-description` : undefined;
};

const firstError = (api: AnyFieldApi): string | undefined => {
    const error = api.state.meta.errors.find((entry) => entry !== undefined && entry !== null && entry !== "");

    return error === undefined ? undefined : String(error);
};

const defaultValueAt = (form: UserForm, name: string): unknown =>
    name
        .split(".")
        .reduce<unknown>(
            (value, key) => (value as Record<string, unknown> | undefined)?.[key],
            form.options.defaultValues,
        );

const FieldGuidance = ({ description, error, id }: { description: string; error: string | undefined; id: string }) =>
    error ? (
        <FieldError id={`${id}-error`}>{error}</FieldError>
    ) : (
        <FieldDescription id={`${id}-description`}>{description}</FieldDescription>
    );

interface UserFieldProps {
    form: UserForm;
    field: FieldConfig;
    defaultValue?: unknown;
    required?: boolean;
    validate?: Validator;
    children: (api: AnyFieldApi, error: string | undefined) => ReactNode;
}

// A field that already has a form value keeps it, the required check runs first, and a disabled field is not validated.
const UserField = ({ children, defaultValue, field, form, required, validate }: UserFieldProps) => {
    const { t: translate } = useTranslation("settings");

    return (
        <form.Field
            name={field.name}
            defaultValue={
                defaultValue !== undefined && defaultValueAt(form, field.name) === undefined ? defaultValue : undefined
            }
            validators={{
                onDynamic: ({ value }: { value: unknown }) => {
                    if (field.disabled) return undefined;

                    if ((required ?? field.required) && isMissing(value)) {
                        return translate("{{item}} is required", { item: field.label });
                    }

                    return validate?.(value);
                },
            }}
        >
            {(api: AnyFieldApi) => children(api, firstError(api))}
        </form.Field>
    );
};

const pattern =
    (expression: RegExp, message: string): Validator =>
    (value) =>
        typeof value === "string" && value !== "" && !expression.test(value) ? message : undefined;

const UserFormField = ({
    field,
    form,
    groupRule,
    idPrefix: explicitIdPrefix,
    onGeneratePassword,
    options,
    usernameRule,
}: UserFormFieldProps) => {
    const generatedId = useId();
    const idPrefix = explicitIdPrefix ?? generatedId;
    const props = { field, form, idPrefix };

    switch (field.name) {
        case "username":
            return <UsernameField {...props} rule={usernameRule} />;
        case "password":
            return <PasswordField {...props} onGeneratePassword={onGeneratePassword} />;
        case "groups":
            return renderByType(props, options, onGeneratePassword, groupRule);
        case "mail":
            return field.meta.multiple ? <MultiEmailField {...props} /> : <EmailField {...props} />;
        case "birthdate":
            return <DateField {...props} />;
        default:
            return renderByType(props, options, onGeneratePassword, groupRule);
    }
};

interface FieldComponentProps {
    field: FieldConfig;
    form: UserForm;
    idPrefix: string;
    onGeneratePassword?: () => void;
    rule?: NameRuleBody;
}

const renderByType = (
    props: FieldComponentProps,
    options?: string[],
    onGeneratePassword?: () => void,
    groupRule?: NameRuleBody,
) => {
    const { field } = props;

    switch (field.meta.type) {
        case "email":
            return field.meta.multiple ? <MultiEmailField {...props} /> : <EmailField {...props} />;
        case "tel":
            return field.meta.multiple ? <MultiValuedTextField {...props} /> : <PhoneField {...props} />;
        case "url":
            return field.meta.multiple ? <MultiValuedTextField {...props} /> : <UrlField {...props} />;
        case "date":
            return field.meta.multiple ? <MultiValuedTextField {...props} /> : <DateField {...props} />;
        case "checkbox":
            return field.meta.multiple ? (
                <MultiValuedTypedField {...props} kind="checkbox" />
            ) : (
                <CheckboxField {...props} />
            );
        case "number":
            return field.meta.multiple ? (
                <MultiValuedTypedField {...props} kind="number" />
            ) : (
                <NumberField {...props} />
            );
        case "groups":
            return <GroupsField {...props} options={options} />;
        case "password":
            return <PasswordField {...props} onGeneratePassword={onGeneratePassword} />;
        case "text":
        default:
            return field.meta.multiple ? (
                <MultiValuedTextField {...props} rule={field.name === "groups" ? groupRule : undefined} />
            ) : (
                <TextField {...props} />
            );
    }
};

interface InputFieldProps extends FieldComponentProps {
    type: string;
    validate?: Validator;
    maxLength?: number;
}

const InputField = ({ field, form, idPrefix, maxLength, type, validate }: InputFieldProps) => {
    const id = fieldId(idPrefix, field.name);

    return (
        <UserField form={form} field={field} defaultValue="" validate={validate}>
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
                    <Input
                        id={id}
                        name={field.name}
                        aria-describedby={describedBy(id, error, field.description)}
                        type={type}
                        error={!!error}
                        required={field.required}
                        disabled={field.disabled}
                        maxLength={maxLength}
                        value={(api.state.value as string | undefined) ?? ""}
                        onChange={(event) => api.handleChange(event.target.value)}
                        onBlur={api.handleBlur}
                    />
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

const TextField = (props: FieldComponentProps) => (
    <InputField {...props} type="text" maxLength={props.field.name === "display_name" ? 100 : undefined} />
);

const DateField = (props: FieldComponentProps) => <InputField {...props} type="date" />;

const EmailField = (props: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");

    return <InputField {...props} type="email" validate={pattern(REGEX.EMAIL, translate("Invalid email address"))} />;
};

const PhoneField = (props: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");

    return (
        <InputField
            {...props}
            type="tel"
            validate={pattern(REGEX.TELEPHONE_NUMBER, translate("Invalid phone number"))}
        />
    );
};

const UrlField = (props: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");

    return (
        <InputField
            {...props}
            type="url"
            validate={(value) => {
                if (!value) return undefined;

                try {
                    new URL(value as string);

                    return undefined;
                } catch {
                    return translate("Invalid {{item}}", { item: translate("URL") });
                }
            }}
        />
    );
};

const UsernameField = (props: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");
    const isValid = useMemo(() => compileNameRule(props.rule), [props.rule]);

    return (
        <InputField
            {...props}
            type="text"
            validate={(value) =>
                !value || !isValid || isValid(value as string)
                    ? undefined
                    : translate(
                          "Usernames must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address.",
                      )
            }
        />
    );
};

const NumberField = ({ field, form, idPrefix }: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <UserField
            form={form}
            field={field}
            validate={(value) =>
                value === undefined || value === null || isNumberValue(value)
                    ? undefined
                    : translate("Invalid {{item}}", { item: field.label })
            }
        >
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
                    <NumberInput
                        id={id}
                        name={field.name}
                        aria-describedby={describedBy(id, error, field.description)}
                        error={!!error}
                        required={field.required}
                        disabled={field.disabled}
                        value={api.state.value as number | string | undefined}
                        onChange={(value) => api.handleChange(value)}
                        onBlur={api.handleBlur}
                    />
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

interface NumberInputProps {
    id?: string;
    name: string;
    "aria-describedby"?: string;
    error: boolean;
    required: boolean;
    disabled?: boolean;
    value: number | string | undefined;
    onChange: (value: number | string | undefined) => void;
    onBlur: () => void;
}

// The form holds the parsed number while the input keeps what was typed, so partial input such as "1." is not
// rewritten under the cursor; the text is only replaced when the value changes from outside, such as a reset.
const NumberInput = ({ onChange, value, ...props }: NumberInputProps) => {
    const toText = (next: number | string | undefined) => (next === undefined || next === null ? "" : String(next));
    const [text, setText] = useState(() => toText(value));
    const [synced, setSynced] = useState(value);

    if (!Object.is(value, synced)) {
        setSynced(value);
        setText(toText(value));
    }

    return (
        <Input
            {...props}
            type="number"
            value={text}
            onChange={(event) => {
                const next = event.target.value === "" ? undefined : toNumberValue(event.target.value);

                setText(event.target.value);
                setSynced(next);
                onChange(next);
            }}
        />
    );
};

const MultiValuedTextField = ({ field, form, idPrefix, rule }: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);
    const isValid = useMemo(() => compileNameRule(rule), [rule]);

    return (
        <UserField
            form={form}
            field={field}
            defaultValue={[]}
            validate={(value) =>
                !isValid || ((value as null | string[]) ?? []).every((entry) => isValid(entry))
                    ? undefined
                    : translate(
                          "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
                      )
            }
        >
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>
                        {translate("{{item}} (Press Enter to add multiple)", { item: field.label })}
                    </FieldLabel>
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        freeSolo
                        options={[]}
                        value={Array.isArray(api.state.value) ? api.state.value : []}
                        onChange={(entries) => api.handleChange(entries)}
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={field.label}
                    />
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

const MultiValuedTypedField = ({
    field,
    form,
    idPrefix,
    kind,
}: FieldComponentProps & { kind: "checkbox" | "number" }) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);
    const isNumber = kind === "number";

    return (
        <UserField
            form={form}
            field={field}
            defaultValue={[]}
            validate={(value) =>
                !isNumber || (Array.isArray(value) && value.every((entry) => isNumberValue(entry)))
                    ? undefined
                    : translate("Invalid {{item}}", { item: field.label })
            }
        >
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>
                        {isNumber
                            ? translate("{{item}} (Press Enter to add multiple)", { item: field.label })
                            : field.label}
                    </FieldLabel>
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        freeSolo={isNumber}
                        options={isNumber ? [] : ["true", "false"]}
                        value={Array.isArray(api.state.value) ? api.state.value.map(String) : []}
                        onChange={(entries) =>
                            api.handleChange(
                                entries.map((entry) => (isNumber ? toNumberValue(entry) : entry === "true")),
                            )
                        }
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={field.label}
                    />
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

const PasswordField = ({ field, form, idPrefix, onGeneratePassword }: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");
    const [visible, setVisible] = useState(false);
    const id = fieldId(idPrefix, field.name);

    return (
        <UserField
            form={form}
            field={field}
            validate={(value) =>
                typeof value === "string" && isPasswordTooLong(value)
                    ? translate("The password must not be longer than {{max}} bytes", { max: PasswordMaxLength })
                    : undefined
            }
        >
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
                    <InputGroup>
                        <InputGroupInput
                            id={id}
                            name={field.name}
                            aria-describedby={describedBy(id, error, field.description)}
                            type={visible ? "text" : "password"}
                            autoComplete="new-password"
                            error={!!error}
                            required={field.required}
                            disabled={field.disabled}
                            value={(api.state.value as string | undefined) ?? ""}
                            onChange={(event) => {
                                setVisible(false);
                                api.handleChange(event.target.value);
                            }}
                            onBlur={api.handleBlur}
                        />
                        <InputGroupAddon align="inline-end">
                            <InputGroupButton
                                aria-label={visible ? translate("Hide Password") : translate("Show Password")}
                                onClick={() => setVisible((prev) => !prev)}
                                type="button"
                            >
                                {visible ? <EyeOffIcon /> : <EyeIcon />}
                            </InputGroupButton>
                        </InputGroupAddon>
                    </InputGroup>
                    {onGeneratePassword && (
                        <Button
                            disabled={field.disabled}
                            id={`${idPrefix}-generate-password`}
                            onClick={() => {
                                setVisible(true);
                                onGeneratePassword();
                            }}
                            variant="ghost"
                            size="sm"
                            type="button"
                        >
                            {translate("Generate Password")}
                        </Button>
                    )}
                    {onGeneratePassword && (
                        <CopyButton
                            variant="ghost"
                            tooltip={translate("Click to Copy")}
                            value={(api.state.value as string | undefined) ?? ""}
                        >
                            {translate("Copy")}
                        </CopyButton>
                    )}
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

const GroupsField = ({ field, form, idPrefix, options = [] }: FieldComponentProps & { options?: string[] }) => {
    const id = fieldId(idPrefix, field.name);

    return (
        <UserField form={form} field={field} defaultValue={[]}>
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        options={options}
                        value={Array.isArray(api.state.value) ? api.state.value : []}
                        onChange={(entries) => api.handleChange(entries)}
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={field.label}
                    />
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

const CheckboxField = ({ field, form, idPrefix }: FieldComponentProps) => {
    const id = fieldId(idPrefix, field.name);

    return (
        <UserField form={form} field={field} defaultValue={false} required={false}>
            {(api, error) => (
                <div className="flex flex-col gap-1.5">
                    <div className="flex items-center gap-2">
                        <Checkbox
                            id={id}
                            name={field.name}
                            aria-describedby={describedBy(id, error, field.description)}
                            disabled={field.disabled}
                            checked={!!api.state.value}
                            onCheckedChange={(checked) => api.handleChange(!!checked)}
                            onBlur={api.handleBlur}
                        />
                        <Label htmlFor={id}>{field.label}</Label>
                    </div>
                    {error || field.description ? (
                        <FieldGuidance id={id} error={error} description={field.description} />
                    ) : null}
                </div>
            )}
        </UserField>
    );
};

const MultiEmailField = ({ field, form, idPrefix }: FieldComponentProps) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <UserField
            form={form}
            field={field}
            defaultValue={[]}
            validate={(value) => {
                if (!value || (Array.isArray(value) && value.length === 0)) return undefined;

                const emails = Array.isArray(value) ? value : [value];

                return emails.every((email) => typeof email === "string" && REGEX.EMAIL.test(email))
                    ? undefined
                    : translate("One or more invalid email addresses");
            }}
        >
            {(api, error) => (
                <Field data-invalid={!!error}>
                    <FieldLabel htmlFor={id}>
                        {translate("{{item}} (comma-separated)", { item: field.label })}
                    </FieldLabel>
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        freeSolo
                        options={[]}
                        value={Array.isArray(api.state.value) ? api.state.value : []}
                        onChange={(entries) => api.handleChange(entries)}
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={translate("email1@example.com, email2@example.com")}
                    />
                    <FieldGuidance id={id} error={error} description={field.description} />
                </Field>
            )}
        </UserField>
    );
};

export default UserFormField;
