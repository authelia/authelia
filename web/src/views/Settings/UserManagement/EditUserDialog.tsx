// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect, useState } from "react";

import { revalidateLogic, useForm, useStore } from "@tanstack/react-form";
import { useTranslation } from "react-i18next";

import { Alert, AlertDescription } from "@components/UI/Alert";
import { Button } from "@components/UI/Button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@components/UI/Dialog";
import { Spinner } from "@components/UI/Spinner";
import UserFormField from "@components/UserInputField";
import { useNotifications } from "@contexts/NotificationsContext";
import { useAdminAction } from "@hooks/AdminAction";
import { useAllGroupsGET } from "@hooks/GroupManagement";
import { useUserManagementAttributeMetadataGET } from "@hooks/UserManagement";
import {
    UserDetailsExtended,
    attributeFormPath,
    attributeLabel,
    changedFormFields,
    extraAttributeName,
    fromExtraFormValues,
    isRequiredAttribute,
    nonMaskableFields,
    sortRequiredFields,
    toExtraFormValues,
} from "@models/UserManagement";
import { getErrorCode, translateErrorCode } from "@services/ErrorCode";
import { UserAttributeMetadataBody, patchChangeUser } from "@services/UserManagement";
import VerifyExitDialog from "@views/Settings/Common/VerifyExitDialog";

interface Props {
    user: UserDetailsExtended;
    open: boolean;
    onClose: () => void;
    onSuccess: () => void;
}

const basicFields = ["username", "groups", "mail"];

const standardOptionalFields = [
    "display_name",
    "given_name",
    "middle_name",
    "family_name",
    "nickname",
    "phone_number",
    "phone_extension",
    "birthdate",
    "gender",
    "website",
    "profile",
    "picture",
    "zoneinfo",
    "locale",
    "street_address",
    "locality",
    "region",
    "postal_code",
    "country",
];

// Fields that are excluded from editing
const toFormValues = (user: UserDetailsExtended): UserDetailsExtended => ({
    ...user,
    address: user.address || {},
    extra: toExtraFormValues(user.extra),
});

const excludedFields = [
    "password",
    "last_logged_in",
    "last_password_change",
    "user_created_at",
    "method",
    "has_totp",
    "has_webauthn",
    "has_duo",
];

const assignField = <K extends keyof UserDetailsExtended>(
    target: Partial<UserDetailsExtended>,
    key: K,
    value: UserDetailsExtended[K],
) => {
    target[key] = value;
};

const EditUserDialog = ({ onClose, onSuccess, open, user }: Props) => {
    const { t: translate } = useTranslation("settings");
    const { createSuccessNotification } = useNotifications();
    const { pending, run } = useAdminAction();
    const { data: metadata, error, isFetching: loading } = useUserManagementAttributeMetadataGET(open);
    const [showAdditional, setShowAdditional] = useState(false);
    const [verifyExitDialogOpen, setVerifyExitDialogOpen] = useState(false);
    const [wasOpen, setWasOpen] = useState(open);
    const [loadedUser, setLoadedUser] = useState(user);
    const [defaultValues, setDefaultValues] = useState(() => toFormValues(user));

    // Check if groups field uses "groups" type (LDAP) or "text" type (file provider)
    const groupsFieldType = metadata?.supported_attributes?.groups?.type;
    const shouldFetchGroups = groupsFieldType === "groups";

    const {
        data: groups,
        error: groupsQueryError,
        isFetching: groupsLoading,
    } = useAllGroupsGET(open && shouldFetchGroups);
    // A disabled query still reports a cached error, which only matters when the groups are needed.
    const groupsError = shouldFetchGroups ? groupsQueryError : null;

    const form = useForm({
        // TanStack Form re-applies changed defaultValues to an untouched form on every render, so the defaults are held
        // in state and only move when a user is loaded or saved.
        defaultValues,
        onSubmit: ({ value }) => onSubmit(value),
        validationLogic: revalidateLogic({ mode: "submit", modeAfterSubmission: "change" }),
    });
    const isDirty = useStore(
        form.store,
        (state) => changedFormFields(Object.keys(state.fieldMeta), state.values, defaultValues).length > 0,
    );

    useEffect(() => {
        form.reset(defaultValues);
    }, [defaultValues, form]);

    if (open !== wasOpen) {
        setWasOpen(open);
        if (!open) {
            setShowAdditional(false);
            setVerifyExitDialogOpen(false);
        }
    }

    if (open && user !== loadedUser && !isDirty) {
        setLoadedUser(user);
        setDefaultValues(toFormValues(user));
    }

    const categorizeFields = () => {
        if (!metadata) return { basic: [], extra: [], optional: [], required: [] };

        const allSupportedFields = Object.keys(metadata.supported_attributes);

        const basic: string[] = [];
        const required: string[] = [];
        const optional: string[] = [];
        const extra: string[] = [];

        allSupportedFields.forEach((fieldName) => {
            if (excludedFields.includes(fieldName)) return;

            const isRequiredField = isRequiredAttribute(metadata.required_attributes, fieldName);
            const isBasicField = basicFields.includes(fieldName);
            const isStandardOptionalField = standardOptionalFields.includes(fieldName);

            const isExtra = !isBasicField && !isStandardOptionalField;

            if (isBasicField) {
                basic.push(fieldName);
            } else if (isRequiredField) {
                required.push(fieldName);
            } else if (isExtra) {
                extra.push(fieldName);
            } else {
                optional.push(fieldName);
            }
        });

        basic.sort((a, b) => basicFields.indexOf(a) - basicFields.indexOf(b));
        optional.sort((a, b) => standardOptionalFields.indexOf(a) - standardOptionalFields.indexOf(b));

        return { basic, extra, optional, required: sortRequiredFields(required, standardOptionalFields) };
    };

    const { basic, extra, optional, required } = categorizeFields();

    const buildFieldConfig = (attributes: UserAttributeMetadataBody, fieldName: string) => {
        return {
            description: translate(`user_management.attributes.${fieldName}.description`, { defaultValue: "" }),
            disabled: pending || nonMaskableFields.includes(fieldName),
            label: translate(`user_management.attributes.${fieldName}.label`, {
                defaultValue: attributeLabel(fieldName),
            }),
            meta: attributes.supported_attributes[fieldName],
            name: attributeFormPath(fieldName),
            required: isRequiredAttribute(attributes.required_attributes, fieldName),
        };
    };

    const buildFieldConfigs = (fieldNames: string[]) =>
        metadata ? fieldNames.map((fieldName) => buildFieldConfig(metadata, fieldName)) : [];

    const shownByDefaultFields = [...buildFieldConfigs(basic), ...buildFieldConfigs(required)];
    const additionalFields = [...buildFieldConfigs(optional), ...buildFieldConfigs(extra)];

    const renderField = (field: ReturnType<typeof buildFieldConfig>) => (
        <UserFormField
            key={field.name}
            idPrefix="edit-user"
            field={field}
            form={form}
            options={groups}
            usernameRule={metadata?.username_rule}
            groupRule={metadata?.group_rule}
        />
    );

    const onSubmit = (data: UserDetailsExtended) =>
        run(async () => {
            const updateMask: string[] = [];
            const changedData: Partial<UserDetailsExtended> = {};

            changedFormFields(Object.keys(form.state.fieldMeta), data, defaultValues).forEach((name) => {
                const [key, nested] = name.split(".", 2) as [keyof UserDetailsExtended, string | undefined];

                if (key === "extra" && nested !== undefined) {
                    updateMask.push(`extra.${extraAttributeName(nested)}`);
                    changedData.extra = fromExtraFormValues(data.extra);
                } else if (key === "address" && nested !== undefined) {
                    updateMask.push(nested);
                    changedData.address = data.address;
                } else {
                    updateMask.push(key as string);
                    assignField(changedData, key, data[key]);
                }
            });

            if (updateMask.length === 0) {
                createSuccessNotification(translate("No changes to save"));
                handleClose();
                return;
            }

            await patchChangeUser(user.username, changedData, updateMask);
            createSuccessNotification(translate("User modified successfully."));
            setDefaultValues(data);
            onSuccess();
            onClose();
        }, translate("Error modifying user"));

    const handleClose = () => {
        setVerifyExitDialogOpen(false);
        onClose();
    };

    const handleSafeClose = () => {
        if (pending) return;

        if (isDirty) {
            setVerifyExitDialogOpen(true);
        } else {
            handleClose();
        }
    };

    const handleConfirmExit = () => {
        form.reset();
        handleClose();
    };

    const handleCancelExit = () => {
        setVerifyExitDialogOpen(false);
    };

    return (
        <>
            <Dialog open={open} onOpenChange={() => handleSafeClose()}>
                <DialogContent id="edit-user-dialog" className="sm:max-w-lg" showCloseButton={false}>
                    <DialogHeader>
                        <DialogTitle>
                            {translate("Edit {{item}}: {{name}}", { item: translate("User"), name: user.username })}
                        </DialogTitle>
                    </DialogHeader>

                    {(loading || groupsLoading) && <Spinner size={20} />}

                    {error && (
                        <Alert variant="destructive">
                            <AlertDescription>
                                {translateErrorCode(
                                    translate,
                                    getErrorCode(error),
                                    translate("Error loading the user attributes"),
                                )}
                            </AlertDescription>
                        </Alert>
                    )}
                    {groupsError && (
                        <Alert variant="destructive">
                            <AlertDescription>
                                {translateErrorCode(
                                    translate,
                                    getErrorCode(groupsError),
                                    translate("Error loading groups"),
                                )}
                            </AlertDescription>
                        </Alert>
                    )}

                    {!error && !groupsError && metadata && (!shouldFetchGroups || groups) && (
                        <form
                            noValidate
                            className="grid gap-4"
                            onSubmit={(event) => {
                                event.preventDefault();
                                event.stopPropagation();
                                void form.handleSubmit();
                            }}
                        >
                            {shownByDefaultFields.map(renderField)}

                            {additionalFields.length > 0 && (
                                <Button
                                    id="edit-user-toggle-additional"
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    className="w-fit"
                                    onClick={() => setShowAdditional(!showAdditional)}
                                >
                                    {showAdditional
                                        ? translate("Hide Additional Fields")
                                        : translate("Show Additional Fields")}
                                </Button>
                            )}

                            {showAdditional && additionalFields.map(renderField)}

                            <DialogFooter>
                                <Button
                                    id="edit-user-cancel"
                                    type="button"
                                    variant="ghost"
                                    disabled={pending}
                                    onClick={handleSafeClose}
                                >
                                    {translate("Cancel")}
                                </Button>
                                <Button
                                    id="edit-user-submit"
                                    type="submit"
                                    color="primary"
                                    disabled={!isDirty || pending}
                                >
                                    {translate("Save")}
                                </Button>
                            </DialogFooter>
                        </form>
                    )}
                </DialogContent>
            </Dialog>
            <VerifyExitDialog open={verifyExitDialogOpen} onConfirm={handleConfirmExit} onCancel={handleCancelExit} />
        </>
    );
};

export default EditUserDialog;
