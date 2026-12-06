// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useId, useMemo, useState } from "react";

import { EyeIcon, EyeOffIcon } from "lucide-react";
import {
    Control,
    Controller,
    FieldErrors,
    FieldError as FormFieldError,
    Path,
    PathValue,
    RegisterOptions,
    UseFormRegister,
    get,
    useWatch,
} from "react-hook-form";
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
import { CreateUserRequest, UserDetailsExtended, compileNameRule } from "@models/UserManagement";
import { AttributeMetadata, NameRuleBody } from "@services/UserManagement";
import { PasswordMaxLength, isPasswordTooLong } from "@utils/PasswordLength";

const INTEGER_PATTERN = /^-?\d+$/;
const INTEGRAL_DECIMAL_PATTERN = /^(-?\d+)\.0*$/;

const toNumberValue = (input: unknown): number | string => {
    if (typeof input !== "string") return Number(input);

    const trimmed = input.trim();
    const integral = INTEGRAL_DECIMAL_PATTERN.exec(trimmed)?.[1] ?? trimmed;
    const parsed = Number(integral);

    if (INTEGER_PATTERN.test(integral)) return Number.isSafeInteger(parsed) ? parsed : integral;

    return Number.isInteger(parsed) && !Number.isSafeInteger(parsed) ? trimmed : parsed;
};

const isNumberValue = (entry: unknown) =>
    typeof entry === "number" ? Number.isFinite(entry) : typeof entry === "string" && INTEGER_PATTERN.test(entry);

interface UserFormFieldProps<T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest> {
    field: {
        name: Path<T>;
        meta: AttributeMetadata;
        label: string;
        description: string;
        required: boolean;
        disabled?: boolean;
    };
    register: UseFormRegister<T>;
    control: Control<T>;
    errors: FieldErrors<T>;
    options?: string[];
    onGeneratePassword?: () => void;
    idPrefix?: string;
    usernameRule?: NameRuleBody;
    groupRule?: NameRuleBody;
}

const fieldId = (idPrefix: string | undefined, name: string) =>
    idPrefix ? `${idPrefix}-${name.replaceAll(".", "-")}` : undefined;

const describedBy = (id: string | undefined, error: FormFieldError | undefined, description: string) => {
    if (!id) return undefined;

    if (error?.message) return `${id}-error`;

    return error || !description ? undefined : `${id}-description`;
};

const FieldGuidance = ({
    description,
    error,
    id,
}: {
    description: string;
    error: FormFieldError | undefined;
    id: string | undefined;
}) =>
    error ? (
        <FieldError id={id && `${id}-error`}>{error.message?.toString()}</FieldError>
    ) : (
        <FieldDescription id={id && `${id}-description`}>{description}</FieldDescription>
    );

const UserFormField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    errors,
    field,
    groupRule,
    idPrefix: explicitIdPrefix,
    onGeneratePassword,
    options,
    register,
    usernameRule,
}: UserFormFieldProps<T>) => {
    const generatedId = useId();
    const idPrefix = explicitIdPrefix ?? generatedId;
    const error = get(errors, field.name) as FormFieldError | undefined;

    switch (field.name as string) {
        case "username":
            return (
                <UsernameField
                    field={field}
                    idPrefix={idPrefix}
                    register={register}
                    error={error}
                    control={control}
                    rule={usernameRule}
                />
            );
        case "password":
            return (
                <PasswordField
                    field={field}
                    idPrefix={idPrefix}
                    register={register}
                    error={error}
                    onGeneratePassword={onGeneratePassword}
                    control={control}
                />
            );

        case "groups":
            return renderByType(field, register, control, error, options, onGeneratePassword, idPrefix, groupRule);

        case "mail":
            if (field.meta.multiple) {
                return (
                    <MultiEmailField
                        field={field}
                        idPrefix={idPrefix}
                        register={register}
                        control={control}
                        error={error}
                    />
                );
            }
            return <EmailField field={field} idPrefix={idPrefix} register={register} error={error} />;

        case "birthdate":
            return <DateField field={field} idPrefix={idPrefix} register={register} control={control} error={error} />;

        default:
            return renderByType(field, register, control, error, options, onGeneratePassword, idPrefix, groupRule);
    }
};

const renderByType = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>(
    field: UserFormFieldProps<T>["field"],
    register: UseFormRegister<T>,
    control: Control<T>,
    error: FormFieldError | undefined,
    options?: string[],
    onGeneratePassword?: () => void,
    idPrefix?: string,
    groupRule?: NameRuleBody,
) => {
    switch (field.meta.type) {
        case "email":
            if (field.meta.multiple) {
                return (
                    <MultiEmailField
                        field={field}
                        idPrefix={idPrefix}
                        register={register}
                        control={control}
                        error={error}
                    />
                );
            }
            return <EmailField field={field} idPrefix={idPrefix} register={register} error={error} />;

        case "tel":
            if (field.meta.multiple) {
                return multiText(field, idPrefix, register, control, error);
            }
            return <PhoneField field={field} idPrefix={idPrefix} register={register} error={error} />;

        case "url":
            if (field.meta.multiple) {
                return multiText(field, idPrefix, register, control, error);
            }
            return <UrlField field={field} idPrefix={idPrefix} register={register} error={error} />;

        case "date":
            if (field.meta.multiple) {
                return multiText(field, idPrefix, register, control, error);
            }
            return <DateField field={field} idPrefix={idPrefix} register={register} control={control} error={error} />;

        case "checkbox":
            if (field.meta.multiple) {
                return (
                    <MultiValuedTypedField
                        field={field}
                        idPrefix={idPrefix}
                        register={register}
                        control={control}
                        error={error}
                        kind="checkbox"
                    />
                );
            }
            return (
                <CheckboxField field={field} idPrefix={idPrefix} register={register} control={control} error={error} />
            );

        case "number":
            if (field.meta.multiple) {
                return (
                    <MultiValuedTypedField
                        field={field}
                        idPrefix={idPrefix}
                        register={register}
                        control={control}
                        error={error}
                        kind="number"
                    />
                );
            }
            return <NumberField field={field} idPrefix={idPrefix} register={register} error={error} />;

        case "groups":
            return (
                <GroupsField
                    field={field}
                    idPrefix={idPrefix}
                    control={control}
                    error={error}
                    options={options}
                    register={register}
                />
            );

        case "password":
            return (
                <PasswordField
                    field={field}
                    idPrefix={idPrefix}
                    register={register}
                    error={error}
                    onGeneratePassword={onGeneratePassword}
                    control={control}
                />
            );

        case "text":
        default:
            if (field.meta.multiple) {
                return (
                    <MultiValuedTextField
                        field={field}
                        idPrefix={idPrefix}
                        register={register}
                        error={error}
                        control={control}
                        rule={field.name === "groups" ? groupRule : undefined}
                    />
                );
            }
            return <TextField field={field} idPrefix={idPrefix} register={register} error={error} />;
    }
};

const rulesFor = <T extends CreateUserRequest | UserDetailsExtended>(
    field: { disabled?: boolean },
    rules: RegisterOptions<T, Path<T>>,
): RegisterOptions<T, Path<T>> => (field.disabled ? { setValueAs: rules.setValueAs } : rules);

const initialValue = <T extends CreateUserRequest | UserDetailsExtended>(value: boolean | string[]) =>
    value as unknown as PathValue<T, Path<T>>;

const multiText = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>(
    field: UserFormFieldProps<T>["field"],
    idPrefix: string | undefined,
    register: UseFormRegister<T>,
    control: Control<T>,
    error: FormFieldError | undefined,
) => <MultiValuedTextField field={field} idPrefix={idPrefix} register={register} error={error} control={control} />;

interface FieldComponentProps<T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest> {
    field: UserFormFieldProps<T>["field"];
    register: UseFormRegister<T>;
    error: FormFieldError | undefined;
    control?: Control<T>;
    onGeneratePassword?: () => void;
    idPrefix?: string;
    rule?: NameRuleBody;
}

const TextField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="text"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                maxLength={field.name === "display_name" ? 100 : undefined}
                {...register(
                    field.name,
                    rulesFor(field, {
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const MultiValuedTextField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    error,
    field,
    idPrefix,
    rule,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);
    const isValid = useMemo(() => compileNameRule(rule), [rule]);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>
                {translate("{{item}} (Press Enter to add multiple)", { item: field.label })}
            </FieldLabel>
            <Controller
                name={field.name}
                control={control}
                defaultValue={initialValue<T>([])}
                rules={rulesFor<T>(field, {
                    required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    validate: (value: null | string[]) => {
                        if (!isValid) return true;

                        return (
                            (value ?? []).every((entry) => isValid(entry)) ||
                            translate(
                                "Group names must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, and may contain spaces only between other characters.",
                            )
                        );
                    },
                })}
                render={({ field: { onChange, value } }) => (
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        freeSolo
                        options={[]}
                        value={Array.isArray(value) ? value : []}
                        onChange={onChange}
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={field.label}
                    />
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const MultiValuedTypedField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    error,
    field,
    idPrefix,
    kind,
}: FieldComponentProps<T> & { kind: "checkbox" | "number" }) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);
    const isNumber = kind === "number";

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>
                {isNumber ? translate("{{item}} (Press Enter to add multiple)", { item: field.label }) : field.label}
            </FieldLabel>
            <Controller
                name={field.name}
                control={control}
                defaultValue={initialValue<T>([])}
                rules={rulesFor<T>(field, {
                    required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    validate: (value: unknown) =>
                        !isNumber ||
                        (Array.isArray(value) && value.every((entry) => isNumberValue(entry))) ||
                        translate("Invalid {{item}}", { item: field.label }),
                })}
                render={({ field: { onChange, value } }) => (
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        freeSolo={isNumber}
                        options={isNumber ? [] : ["true", "false"]}
                        value={Array.isArray(value) ? value.map(String) : []}
                        onChange={(entries) =>
                            onChange(entries.map((entry) => (isNumber ? toNumberValue(entry) : entry === "true")))
                        }
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={field.label}
                    />
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const PasswordField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    error,
    field,
    idPrefix,
    onGeneratePassword,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const [visible, setVisible] = useState(false);
    const id = fieldId(idPrefix, field.name);
    const value = useWatch({ control, name: field.name }) as string | undefined;

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Controller
                name={field.name}
                control={control}
                rules={rulesFor<T>(field, {
                    required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    validate: (value: unknown) =>
                        typeof value === "string" && isPasswordTooLong(value)
                            ? translate("The password must not be longer than {{max}} bytes", {
                                  max: PasswordMaxLength,
                              })
                            : true,
                })}
                render={({ field: controllerField }) => (
                    <InputGroup>
                        <InputGroupInput
                            {...controllerField}
                            onChange={(event) => {
                                setVisible(false);
                                controllerField.onChange(event);
                            }}
                            id={id}
                            aria-describedby={describedBy(id, error, field.description)}
                            type={visible ? "text" : "password"}
                            autoComplete="new-password"
                            error={!!error}
                            required={field.required}
                            disabled={field.disabled}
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
                )}
            />
            {onGeneratePassword && (
                <Button
                    disabled={field.disabled}
                    id={idPrefix ? `${idPrefix}-generate-password` : undefined}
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
                <CopyButton variant="ghost" tooltip={translate("Click to Copy")} value={value ?? ""}>
                    {translate("Copy")}
                </CopyButton>
            )}
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const GroupsField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    error,
    field,
    idPrefix,
    options = [],
}: FieldComponentProps<T> & { options?: string[] }) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Controller
                name={field.name}
                control={control}
                defaultValue={initialValue<T>([])}
                rules={rulesFor<T>(field, {
                    required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                })}
                render={({ field: { onChange, value } }) => (
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        options={options}
                        value={Array.isArray(value) ? value : []}
                        onChange={onChange}
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={field.label}
                    />
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const CheckboxField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    error,
    field,
    idPrefix,
}: FieldComponentProps<T>) => {
    const id = fieldId(idPrefix, field.name);

    return (
        <div className="flex flex-col gap-1.5">
            <div className="flex items-center gap-2">
                <Controller
                    name={field.name}
                    control={control}
                    defaultValue={initialValue<T>(false)}
                    render={({ field: { onChange, value, ...rest } }) => (
                        <Checkbox
                            id={id}
                            aria-describedby={describedBy(id, error, field.description)}
                            disabled={field.disabled}
                            checked={!!value}
                            onCheckedChange={(checked) => onChange(!!checked)}
                            {...rest}
                        />
                    )}
                />
                <Label htmlFor={id}>{field.label}</Label>
            </div>
            {error || field.description ? (
                <FieldGuidance id={id} error={error} description={field.description} />
            ) : null}
        </div>
    );
};

const EmailField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="email"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                {...register(
                    field.name,
                    rulesFor(field, {
                        pattern: {
                            message: translate("Invalid email address"),
                            value: REGEX.EMAIL,
                        },
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const UsernameField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
    rule,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);
    const isValid = useMemo(() => compileNameRule(rule), [rule]);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="text"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                {...register(
                    field.name,
                    rulesFor(field, {
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                        validate: (value: string) => {
                            if (!value || !isValid) return true;

                            return (
                                isValid(value) ||
                                translate(
                                    "Usernames must be 1 to 100 characters of letters, numbers, periods, hyphens and underscores, or a valid email address.",
                                )
                            );
                        },
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const NumberField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="number"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                {...register(
                    field.name,
                    rulesFor(field, {
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                        setValueAs: (value: unknown) => (value === "" ? undefined : toNumberValue(value)),
                        validate: (value: unknown) =>
                            value === undefined ||
                            value === null ||
                            isNumberValue(value) ||
                            translate("Invalid {{item}}", { item: field.label }),
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const PhoneField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="tel"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                {...register(
                    field.name,
                    rulesFor(field, {
                        pattern: {
                            message: translate("Invalid phone number"),
                            value: REGEX.TELEPHONE_NUMBER,
                        },
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const UrlField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="url"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                {...register(
                    field.name,
                    rulesFor(field, {
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                        validate: (value: string) => {
                            if (!value) return true;
                            try {
                                new URL(value);
                                return true;
                            } catch {
                                return translate("Invalid {{item}}", { item: translate("URL") });
                            }
                        },
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const DateField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    error,
    field,
    idPrefix,
    register,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
            <Input
                id={id}
                aria-describedby={describedBy(id, error, field.description)}
                type="date"
                error={!!error}
                required={field.required}
                disabled={field.disabled}
                {...register(
                    field.name,
                    rulesFor(field, {
                        required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    }),
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

const MultiEmailField = <T extends CreateUserRequest | UserDetailsExtended = CreateUserRequest>({
    control,
    error,
    field,
    idPrefix,
}: FieldComponentProps<T>) => {
    const { t: translate } = useTranslation("settings");
    const id = fieldId(idPrefix, field.name);

    return (
        <Field data-invalid={!!error}>
            <FieldLabel htmlFor={id}>{translate("{{item}} (comma-separated)", { item: field.label })}</FieldLabel>
            <Controller
                name={field.name}
                control={control}
                defaultValue={initialValue<T>([])}
                rules={rulesFor<T>(field, {
                    required: field.required ? translate("{{item}} is required", { item: field.label }) : false,
                    validate: (value: string[]) => {
                        if (!value || value.length === 0) return true;

                        const emails = Array.isArray(value) ? value : [value];
                        const allValid = emails.every((email) => typeof email === "string" && REGEX.EMAIL.test(email));

                        return allValid || translate("One or more invalid email addresses");
                    },
                })}
                render={({ field: { onChange, value } }) => (
                    <Combobox
                        id={id}
                        aria-describedby={describedBy(id, error, field.description)}
                        freeSolo
                        options={[]}
                        value={Array.isArray(value) ? value : []}
                        onChange={onChange}
                        error={!!error}
                        disabled={field.disabled}
                        placeholder={translate("email1@example.com, email2@example.com")}
                    />
                )}
            />
            <FieldGuidance id={id} error={error} description={field.description} />
        </Field>
    );
};

export default UserFormField;
