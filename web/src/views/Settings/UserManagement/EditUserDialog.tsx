// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import { useEffect, useState } from "react";

import { Path, useForm } from "react-hook-form";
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
import { UserDetailsExtended, addressFields, attributeLabel, nonMaskableFields } from "@models/UserManagement";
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
    const [metadata, refetch, loading, error] = useUserManagementAttributeMetadataGET();
    const [groups, groupsRefetch, groupsLoading, groupsError] = useAllGroupsGET();
    const [showAdditional, setShowAdditional] = useState(false);
    const [verifyExitDialogOpen, setVerifyExitDialogOpen] = useState(false);
    const [wasOpen, setWasOpen] = useState(open);
    const [loadedUser, setLoadedUser] = useState(user);

    // Check if groups field uses "groups" type (LDAP) or "text" type (file provider)
    const groupsFieldType = metadata?.supported_attributes?.groups?.type;
    const shouldFetchGroups = groupsFieldType === "groups";

    useEffect(() => {
        if (open) refetch();
    }, [open, refetch]);

    useEffect(() => {
        if (open && shouldFetchGroups) groupsRefetch();
    }, [open, shouldFetchGroups, groupsRefetch]);

    const {
        control,
        formState: { dirtyFields, errors, isDirty },
        handleSubmit,
        register,
        reset,
    } = useForm<UserDetailsExtended>({
        defaultValues: user,
    });

    useEffect(() => {
        reset({ ...loadedUser, address: loadedUser.address || {} });
    }, [loadedUser, reset]);

    if (open !== wasOpen) {
        setWasOpen(open);
        if (!open) {
            setShowAdditional(false);
            setVerifyExitDialogOpen(false);
        }
    }

    if (open && user !== loadedUser && !isDirty) {
        setLoadedUser(user);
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

            const isRequiredField = metadata.required_attributes.includes(fieldName);
            const isBasicField = basicFields.includes(fieldName);
            const isStandardOptionalField = standardOptionalFields.includes(fieldName);

            const isExtra = !isBasicField && !isStandardOptionalField;

            if (isBasicField) {
                basic.push(fieldName);
            } else if (isRequiredField && !isExtra) {
                required.push(fieldName);
            } else if (isExtra) {
                extra.push(fieldName);
            } else {
                optional.push(fieldName);
            }
        });

        basic.sort((a, b) => basicFields.indexOf(a) - basicFields.indexOf(b));
        required.sort((a, b) => standardOptionalFields.indexOf(a) - standardOptionalFields.indexOf(b));
        optional.sort((a, b) => standardOptionalFields.indexOf(a) - standardOptionalFields.indexOf(b));

        return { basic, extra, optional, required };
    };

    const { basic, extra, optional, required } = categorizeFields();

    const buildFieldConfig = (attributes: UserAttributeMetadataBody, fieldName: string) => {
        const isAddressField = addressFields.includes(fieldName);
        // Extra attribute names from the backend already carry the "extra." prefix (e.g. "extra.test_flag"),
        // so they need no further prefixing here - only bare address subfields do.
        const fieldPath = isAddressField ? `address.${fieldName}` : fieldName;

        return {
            description: translate(`user_management.attributes.${fieldName}.description`, { defaultValue: "" }),
            disabled: nonMaskableFields.includes(fieldName),
            label: translate(`user_management.attributes.${fieldName}.label`, {
                defaultValue: attributeLabel(fieldName),
            }),
            meta: attributes.supported_attributes[fieldName],
            name: fieldPath as Path<UserDetailsExtended>,
            required: attributes.required_attributes.includes(fieldName),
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
            register={register}
            control={control}
            errors={errors}
            options={groups}
            usernameRule={metadata?.username_rule}
            groupRule={metadata?.group_rule}
        />
    );

    const onSubmit = (data: UserDetailsExtended) =>
        run(async () => {
            const updateMask: string[] = [];
            const changedData: Partial<UserDetailsExtended> = {};

            (Object.keys(dirtyFields) as Array<keyof UserDetailsExtended>).forEach((key) => {
                if (key === "extra" && dirtyFields.extra) {
                    Object.keys(dirtyFields.extra).forEach((extraKey) => {
                        updateMask.push(`extra.${extraKey}`);
                    });
                    changedData.extra = data.extra;
                } else if (key === "address" && dirtyFields.address) {
                    Object.keys(dirtyFields.address).forEach((addressKey) => {
                        updateMask.push(addressKey);
                    });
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
            reset(data);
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
        reset();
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

                    {!loading && !groupsLoading && !error && !groupsError && metadata && (
                        <form noValidate className="grid gap-4" onSubmit={handleSubmit(onSubmit)}>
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
