// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { evaluate, getBy } from "@tanstack/react-form";

import { NameRuleBody } from "@services/UserManagement.js";

export interface UserAddress {
    street_address?: string;
    locality?: string;
    region?: string;
    postal_code?: string;
    country?: string;
}

export const addressFields = ["street_address", "locality", "region", "postal_code", "country"];

export const nonMaskableFields = ["username", "password", "common_name"];

export interface UserDetailsExtended {
    username: string;
    password?: string;
    common_name?: string;
    groups: string[];

    display_name: string;
    mail: string[];

    given_name?: string;
    family_name?: string;
    middle_name?: string;
    nickname?: string;
    profile?: string;
    picture?: string;
    website?: string;
    gender?: string;
    birthdate?: string;
    zoneinfo?: string;
    locale?: string;
    phone_number?: string;
    phone_extension?: string;

    address?: UserAddress;

    extra?: Record<string, any>;

    // Read-only fields
    last_logged_in?: string;
    last_password_change?: string;
    user_created_at?: string;
    method?: string;
    has_totp: boolean;
    has_webauthn: boolean;
    has_duo: boolean;
}

export interface CreateUserRequest extends Partial<
    Omit<
        UserDetailsExtended,
        | "has_duo"
        | "has_totp"
        | "has_webauthn"
        | "last_logged_in"
        | "last_password_change"
        | "method"
        | "user_created_at"
    >
> {
    username: string;
    password: string;
}

export type NameValidator = (value: string) => boolean;

export function compileNameRule(rule: NameRuleBody | undefined): NameValidator | undefined {
    if (!rule) return undefined;

    try {
        const pattern = new RegExp(rule.pattern, "u");
        const email = rule.email_pattern ? new RegExp(rule.email_pattern, "u") : undefined;

        return (value: string) =>
            pattern.test(value) ||
            (email !== undefined && value.includes("@") && value.length <= rule.max_length && email.test(value));
    } catch {
        return undefined;
    }
}

export function attributeLabel(name: string): string {
    return name
        .replace(/^extra\./, "")
        .split("_")
        .filter((word) => word.length > 0)
        .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
        .join(" ");
}

const extraAttributePrefix = "extra.";

const reservedFormKeys = new Set(["__proto__", "constructor", "prototype"]);

const encodeFormKeyCharacter = (char: string) => `%${char.charCodeAt(0).toString(16).toUpperCase().padStart(2, "0")}`;

const encodeExtraFormKey = (name: string) => {
    const encoded = name.replaceAll(/[%.[\]"'|]/g, encodeFormKeyCharacter);

    return reservedFormKeys.has(encoded) ? `${encodeFormKeyCharacter(encoded.charAt(0))}${encoded.slice(1)}` : encoded;
};

const decodeExtraFormKey = (key: string) =>
    key.replaceAll(/%([0-9A-F]{2})/g, (_, hex: string) => String.fromCharCode(Number.parseInt(hex, 16)));

/**
 * Returns the form path for an attribute name, keeping the name of an extra attribute as one literal key so a name
 * such as "extra.cost.center" is not read as a nested path.
 */
export function attributeFormPath(name: string): string {
    if (addressFields.includes(name)) return `address.${name}`;

    if (name.startsWith(extraAttributePrefix)) {
        return `${extraAttributePrefix}${encodeExtraFormKey(name.slice(extraAttributePrefix.length))}`;
    }

    return name;
}

/**
 * Converts extra attribute values keyed by attribute name into values keyed by form key.
 */
export function toExtraFormValues(extra: Record<string, unknown> | undefined): Record<string, unknown> | undefined {
    if (!extra) return extra;

    return Object.fromEntries(Object.entries(extra).map(([name, value]) => [encodeExtraFormKey(name), value]));
}

/**
 * Converts extra attribute values keyed by form key back into values keyed by attribute name.
 */
export function fromExtraFormValues(extra: Record<string, unknown> | undefined): Record<string, unknown> | undefined {
    if (!extra) return extra;

    return Object.fromEntries(Object.entries(extra).map(([key, value]) => [decodeExtraFormKey(key), value]));
}

/**
 * Returns the attribute name for a form key of an extra attribute.
 */
export function extraAttributeName(key: string): string {
    return decodeExtraFormKey(key);
}

const standardAttributes = new Set([
    "username",
    "password",
    "common_name",
    "display_name",
    "given_name",
    "family_name",
    "middle_name",
    "nickname",
    "gender",
    "birthdate",
    "website",
    "profile",
    "picture",
    "zoneinfo",
    "locale",
    "phone_number",
    "phone_extension",
    "mail",
    "groups",
    ...addressFields,
]);

/**
 * Returns true if the attribute is required, accepting the bare name of an extra attribute as the LDAP backend
 * reports it and the prefixed name as the file backend reports it. A bare name which is also the name of a standard
 * attribute refers to that attribute, not to the extra attribute.
 */
export function isRequiredAttribute(required: string[], name: string): boolean {
    if (required.includes(name)) return true;

    if (!name.startsWith(extraAttributePrefix)) return false;

    const bare = name.slice(extraAttributePrefix.length);

    return !standardAttributes.has(bare) && required.includes(bare);
}

/**
 * Sorts the required fields with the standard fields first in their usual order, followed by the extra attributes by
 * name.
 */
export function sortRequiredFields(fields: string[], standardFields: string[]): string[] {
    const rank = (name: string) => {
        const index = standardFields.indexOf(name);

        return index === -1 ? standardFields.length : index;
    };

    return [...fields].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b));
}

const isBlankFormValue = (value: unknown) =>
    value === undefined ||
    value === null ||
    value === "" ||
    value === false ||
    (Array.isArray(value) && value.length === 0);

/**
 * Returns the form fields whose value differs from the loaded value. A field fills in its own empty value when it
 * mounts, so an unset attribute and an empty field are the same and do not count as a change.
 */
export function changedFormFields(names: string[], values: object, defaults: object): string[] {
    return names.filter((name) => {
        const value = getBy(values, name);
        const initial = getBy(defaults, name);

        return !(isBlankFormValue(value) && isBlankFormValue(initial)) && !evaluate(value, initial);
    });
}
